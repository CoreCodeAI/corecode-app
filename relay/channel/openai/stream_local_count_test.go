package openai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// streamUsageFor relays Chat Completions chunks through OaiStreamHandler as a
// request in the given client format reaches an OpenAI-type channel; the relay
// mode is the one the client's endpoint sets.
func streamUsageFor(t *testing.T, format types.RelayFormat, chunks ...string) *dto.Usage {
	t.Helper()
	gin.SetMode(gin.TestMode)
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
	mode := map[types.RelayFormat]int{
		types.RelayFormatOpenAI: relayconstant.RelayModeChatCompletions,
		types.RelayFormatClaude: relayconstant.RelayModeUnknown,
		types.RelayFormatGemini: relayconstant.RelayModeGemini,
	}[format]
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	info := &relaycommon.RelayInfo{
		OriginModelName: "gemini-3-pro-preview", RelayFormat: format, RelayMode: mode,
		IsStream: true, DisablePing: true, StartTime: time.Now(),
		ChannelMeta:         &relaycommon.ChannelMeta{UpstreamModelName: "gemini-3-pro-preview"},
		ThinkingContentInfo: relaycommon.ThinkingContentInfo{IsFirstThinkingContent: true},
	}
	if format == types.RelayFormatClaude {
		// GenRelayInfoClaude starts every Messages request with this state.
		info.ClaudeConvertInfo = &relaycommon.ClaudeConvertInfo{LastMessagesType: relaycommon.LastMessageTypeNone}
	}
	info.SetEstimatePromptTokens(4000)
	var body strings.Builder
	for _, chunk := range chunks {
		body.WriteString("data: " + chunk + "\n\n")
	}
	body.WriteString("data: [DONE]\n\n")
	usage, apiErr := OaiStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body.String()))})
	require.Nil(t, apiErr)
	require.NotNil(t, usage)
	return usage
}

// Without upstream usage the completion is counted from the streamed text,
// reasoning and tool-call arguments, whatever format the client asked in. The
// expected counts are what main gives the OpenAI format, which it already
// counted; a tool call adds 7 tokens per call on top of its name and arguments.
func TestStreamWithoutUsageCountsCompletionInEveryFormat(t *testing.T) {
	role := `{"id":"c1","model":"gemini-3-pro-preview","choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}`
	stop := `{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`
	for _, tc := range []struct {
		name       string
		chunks     []string
		completion int
	}{
		{"text", []string{role, `{"id":"c1","choices":[{"index":0,"delta":{"content":"The capital of France is Paris, and it sits on the Seine."}}]}`, stop}, 12},
		{"reasoning and text", []string{role, `{"id":"c1","choices":[{"index":0,"delta":{"reasoning_content":"The user asks about geography; recall the capital."}}]}`, `{"id":"c1","choices":[{"index":0,"delta":{"content":"Paris."}}]}`, stop}, 11},
		{"tool call", []string{role, `{"id":"c1","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"t1","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Paris\",\"unit\":\"celsius\"}"}}]}}]}`, `{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`}, 23},
	} {
		for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatClaude, types.RelayFormatGemini} {
			t.Run(tc.name+"/"+string(format), func(t *testing.T) {
				usage := streamUsageFor(t, format, tc.chunks...)
				assert.Equal(t, 4000, usage.PromptTokens)
				assert.Equal(t, tc.completion, usage.CompletionTokens, "completion counted from the streamed output")
			})
		}
	}
}

// Usage the upstream reports replaces the local count in every format.
func TestStreamUpstreamUsageWinsOverLocalCount(t *testing.T) {
	for _, format := range []types.RelayFormat{types.RelayFormatOpenAI, types.RelayFormatClaude, types.RelayFormatGemini} {
		t.Run(string(format), func(t *testing.T) {
			usage := streamUsageFor(t, format,
				`{"id":"c1","choices":[{"index":0,"delta":{"role":"assistant","content":"The capital of France is Paris, and it sits on the Seine."}}]}`,
				`{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
				`{"id":"c1","choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`,
			)
			assert.Equal(t, 7, usage.PromptTokens)
			assert.Equal(t, 3, usage.CompletionTokens)
		})
	}
}

// brokenStreamBody yields data, then runs onEnd and fails the next read, as an
// upstream body does when either side of the relay goes away mid-stream.
type brokenStreamBody struct {
	data  *strings.Reader
	onEnd func()
}

func (b *brokenStreamBody) Read(p []byte) (int, error) {
	if b.data.Len() > 0 {
		return b.data.Read(p)
	}
	b.onEnd()
	return 0, io.ErrUnexpectedEOF
}

func (b *brokenStreamBody) Close() error { return nil }

// A client that leaves before the usage arrives owes its estimated prompt at the
// cache-read rate on every OpenAI stream path. An upstream that breaks off while
// the client is still there bills the estimate as uncached input.
func TestStreamClientGoneBeforeUsageBillsCacheReadFloor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })

	const chatChunk = `{"id":"c1","model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":"hello"}}]}`
	const responsesChunk = `{"type":"response.output_text.delta","delta":"hello"}`
	for _, path := range []struct {
		name    string
		format  types.RelayFormat
		mode    int
		chunk   string
		handler func(*gin.Context, *relaycommon.RelayInfo, *http.Response) (*dto.Usage, *types.NewAPIError)
	}{
		{"chat", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, chatChunk, OaiStreamHandler},
		{"responses", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, responsesChunk, OaiResponsesStreamHandler},
		{"chat via responses", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, responsesChunk, OaiResponsesToChatStreamHandler},
		{"responses via chat", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, chatChunk, OaiChatToResponsesStreamHandler},
	} {
		for _, clientGone := range []bool{true, false} {
			name, wantCached := path.name+"/upstream breaks", 0
			if clientGone {
				name, wantCached = path.name+"/client leaves", 4000
			}
			t.Run(name, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				onEnd := func() {}
				if clientGone {
					onEnd = cancel
				}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx)
				info := &relaycommon.RelayInfo{
					OriginModelName: "gpt-4o", RelayFormat: path.format, RelayMode: path.mode, IsStream: true, DisablePing: true, StartTime: time.Now(),
					ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-4o"},
				}
				info.SetEstimatePromptTokens(4000)
				body := &brokenStreamBody{data: strings.NewReader("data: " + path.chunk + "\n\n"), onEnd: onEnd}
				usage, apiErr := path.handler(c, info, &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body})
				require.Nil(t, apiErr)
				require.NotNil(t, usage)
				assert.Equal(t, clientGone, info.StreamStatus.EndReason == relaycommon.StreamEndReasonClientGone)
				assert.Equal(t, 4000, usage.PromptTokens)
				assert.Equal(t, wantCached, usage.PromptTokensDetails.CachedTokens)
				assert.Positive(t, usage.CompletionTokens)
			})
		}
	}
}
