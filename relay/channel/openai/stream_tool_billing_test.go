package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestObserveStreamChoicesDedupesFunctionCallNames(t *testing.T) {
	info := &relaycommon.RelayInfo{StreamStatus: relaycommon.NewStreamStatus()}
	seen := make(map[string]struct{})
	var names []string

	chunks := []string{
		`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"get_weather","arguments":""}}]}}]}`,
		`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"q\":"}}]}}]}`,
		`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"x\"}"}}]}}]}`,
		`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"id":"c2","type":"function","function":{"name":"get_time","arguments":""}}]}}]}`,
		`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":1,"function":{"arguments":"{}"}}]}}]}`,
	}
	for _, chunk := range chunks {
		observeStreamChoices(info, chunk, seen, &names)
	}

	require.Len(t, names, 2)
	assert.Equal(t, []string{"get_weather", "get_time"}, names)
	assert.Empty(t, info.StreamStatus.ResponseOutcome(), "tool call deltas carry no finish reason")

	observeStreamChoices(info, `{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`, seen, &names)
	assert.Equal(t, "completed", info.StreamStatus.ResponseOutcome())
	assert.False(t, info.PerformanceBusinessRejection)

	filtered := &relaycommon.RelayInfo{StreamStatus: relaycommon.NewStreamStatus()}
	observeStreamChoices(filtered, `{"choices":[{"index":0,"delta":{},"finish_reason":"content_filter"}]}`, map[string]struct{}{}, &names)
	assert.True(t, filtered.PerformanceBusinessRejection)
}

// runOaiStream relays one upstream SSE body through OaiStreamHandler the way
// a request in the given client format reaches an OpenAI-type channel.
func runOaiStream(t *testing.T, format types.RelayFormat, mode int, body string) (*httptest.ResponseRecorder, *gin.Context, *dto.Usage, *types.NewAPIError) {
	t.Helper()
	require.NoError(t, i18n.Init())
	gin.SetMode(gin.TestMode)
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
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
	usage, apiErr := OaiStreamHandler(c, info, &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))})
	return recorder, c, usage, apiErr
}

func sse(chunks ...string) string {
	var b strings.Builder
	for _, chunk := range chunks {
		b.WriteString("data: " + chunk + "\n\n")
	}
	b.WriteString("data: [DONE]\n\n")
	return b.String()
}

// The 12-01 to 12-12 incident: channel 21 answered 200 with a stream that
// carried no content, tool call or usage, and new-api billed the estimated
// prompt for it. Such a stream is an upstream error that has written nothing,
// so the relay loop refunds the pre-consumed quota and may retry.
func TestEmptyStreamIsAnUpstreamErrorBeforeAnyWrite(t *testing.T) {
	empty := map[string]string{
		"role then stop": sse(
			`{"id":"c1","object":"chat.completion.chunk","model":"gemini-3-pro-preview","choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}`,
			`{"id":"c1","object":"chat.completion.chunk","model":"gemini-3-pro-preview","choices":[{"index":0,"delta":{"content":null,"tool_calls":null},"finish_reason":"stop"}]}`,
		),
		"zero usage": sse(
			`{"id":"c1","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":"stop"}],"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}}`,
		),
		"done only": "data: [DONE]\n\n",
	}
	formats := []struct {
		name   string
		format types.RelayFormat
		mode   int
	}{
		{"openai chat", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions},
		{"claude messages", types.RelayFormatClaude, relayconstant.RelayModeUnknown},
		{"gemini native", types.RelayFormatGemini, relayconstant.RelayModeGemini},
	}
	for _, format := range formats {
		for name, body := range empty {
			t.Run(format.name+"/"+name, func(t *testing.T) {
				recorder, c, usage, apiErr := runOaiStream(t, format.format, format.mode, body)
				require.NotNil(t, apiErr, "an empty stream must not settle as a success")
				assert.Nil(t, usage)
				assert.Equal(t, types.ErrorCodeEmptyResponse, apiErr.GetErrorCode())
				assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
				assert.False(t, c.Writer.Written(), "nothing may reach the client before the retry decision")
				assert.Empty(t, recorder.Body.String())
				assert.Equal(t, "retry", service.DecideRelayRetry(c, apiErr, 1).Action)
			})
		}
	}
}

// Output of any kind, or usage the upstream reported, still settles normally.
func TestStreamWithOutputOrUpstreamUsageIsBilled(t *testing.T) {
	role := `{"id":"c1","choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}`
	stop := `{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`
	for _, tc := range []struct {
		name         string
		body         string
		promptTokens int
	}{
		{"content", sse(role, `{"id":"c1","choices":[{"index":0,"delta":{"content":"hello"}}]}`, stop), 4000},
		{"reasoning", sse(role, `{"id":"c1","choices":[{"index":0,"delta":{"reasoning_content":"thinking"}}]}`, stop), 4000},
		{"tool call", sse(role, `{"id":"c1","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"t1","type":"function","function":{"name":"get_weather","arguments":"{}"}}]}}]}`, stop), 4000},
		{"upstream prompt usage, no completion", sse(role, stop, `{"id":"c1","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":0,"total_tokens":12}}`), 12},
	} {
		formats := []struct {
			format types.RelayFormat
			mode   int
		}{
			{types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions},
			{types.RelayFormatClaude, relayconstant.RelayModeUnknown},
			{types.RelayFormatGemini, relayconstant.RelayModeGemini},
		}
		for _, format := range formats {
			t.Run(tc.name+"/"+string(format.format), func(t *testing.T) {
				recorder, _, usage, apiErr := runOaiStream(t, format.format, format.mode, tc.body)
				require.Nil(t, apiErr)
				require.NotNil(t, usage)
				assert.Equal(t, tc.promptTokens, usage.PromptTokens)
				assert.NotEmpty(t, recorder.Body.String())
			})
		}
	}
}
