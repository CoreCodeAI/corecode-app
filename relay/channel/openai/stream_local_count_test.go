package openai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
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

// deliveryRecorder closes delivered once text has reached the client.
type deliveryRecorder struct {
	*httptest.ResponseRecorder
	text      string
	delivered chan struct{}
	once      sync.Once
}

func (r *deliveryRecorder) Flush() {
	r.ResponseRecorder.Flush()
	if strings.Contains(r.Body.String(), r.text) {
		r.once.Do(func() { close(r.delivered) })
	}
}

// A client that leaves before the usage arrives owes its estimated prompt at the
// cache-read rate on every OpenAI stream path. An upstream that breaks off while
// the client is still there logs the estimate as uncached input and is marked as
// cut off, which is not charged.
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
		holds   bool // writes a chunk only when the next one arrives
	}{
		{"chat", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, chatChunk, OaiStreamHandler, true},
		{"responses", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, responsesChunk, OaiResponsesStreamHandler, false},
		{"chat via responses", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, responsesChunk, OaiResponsesToChatStreamHandler, false},
		{"responses via chat", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, chatChunk, OaiChatToResponsesStreamHandler, false},
	} {
		for _, clientGone := range []bool{true, false} {
			name, wantCached := path.name+"/upstream breaks", 0
			if clientGone {
				name, wantCached = path.name+"/client leaves", 4000
			}
			t.Run(name, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				client := &deliveryRecorder{ResponseRecorder: httptest.NewRecorder(), text: "hello", delivered: make(chan struct{})}
				onEnd := func() {}
				if clientGone {
					// A client that leaves while the chunk is being written can
					// end the stream as a failed write instead.
					onEnd = func() {
						if !path.holds {
							select {
							case <-client.delivered:
							case <-time.After(10 * time.Second):
								t.Error("the chunk never reached the client")
							}
						}
						cancel()
					}
				}
				c, _ := gin.CreateTestContext(client)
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
				assert.Equal(t, !clientGone, info.StreamStatus.CutOff())
				assert.Equal(t, 4000, usage.PromptTokens)
				assert.Equal(t, wantCached, usage.PromptTokensDetails.CachedTokens)
				assert.Positive(t, usage.CompletionTokens)
			})
		}
	}
}

// An upstream that finished the answer before it dropped the connection did not
// cut it off, whichever event says so. Usage that runs along with the text does
// not.
func TestStreamIsCutOffOnlyBeforeTheAnswerIsFinished(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })

	const chatText = `{"id":"c1","model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":"hello"}}]}`
	const chatStop = `{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`
	const chatUsage = `{"id":"c1","choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`
	const chatRunningUsage = `{"id":"c1","model":"gpt-4o","choices":[{"index":0,"delta":{"role":"assistant","content":"hello"}}],"usage":{"prompt_tokens":7,"completion_tokens":1,"total_tokens":8}}`
	const responsesText = `{"type":"response.output_text.delta","delta":"hello"}`
	const responsesDone = `{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}}`
	const responsesLimit = `{"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}}`
	type handler func(*gin.Context, *relaycommon.RelayInfo, *http.Response) (*dto.Usage, *types.NewAPIError)
	for _, tc := range []struct {
		name    string
		format  types.RelayFormat
		mode    int
		handler handler
		chunks  []string
		cutOff  bool
	}{
		{"chat, finish reason", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, OaiStreamHandler, []string{chatText, chatStop}, false},
		{"chat, usage without a finish reason", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, OaiStreamHandler, []string{chatText, chatUsage}, false},
		{"chat, running usage", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, OaiStreamHandler, []string{chatRunningUsage}, true},
		{"responses, completed", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, OaiResponsesStreamHandler, []string{responsesText, responsesDone}, false},
		{"responses, limit reached", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, OaiResponsesStreamHandler, []string{responsesText, responsesLimit}, false},
		{"chat via responses, completed", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, OaiResponsesToChatStreamHandler, []string{responsesText, responsesDone}, false},
		{"chat via responses, limit reached", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, OaiResponsesToChatStreamHandler, []string{responsesText, responsesLimit}, false},
		{"responses via chat, finish reason", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, OaiChatToResponsesStreamHandler, []string{chatText, chatStop}, false},
		{"responses via chat, usage without a finish reason", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, OaiChatToResponsesStreamHandler, []string{chatText, chatUsage}, false},
		{"responses via chat, running usage", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, OaiChatToResponsesStreamHandler, []string{chatRunningUsage}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			info := &relaycommon.RelayInfo{
				OriginModelName: "gpt-4o", RelayFormat: tc.format, RelayMode: tc.mode, IsStream: true, DisablePing: true, StartTime: time.Now(),
				ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-4o"},
			}
			body := &brokenStreamBody{data: strings.NewReader("data: " + strings.Join(tc.chunks, "\n\ndata: ") + "\n\n"), onEnd: func() {}}
			_, apiErr := tc.handler(c, info, &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body})
			require.Nil(t, apiErr)
			assert.Equal(t, tc.cutOff, info.StreamStatus.CutOff())
		})
	}
}

// An answer is empty only when no event carried any part of it and the upstream
// gave no reason. An event the gateway cannot read counts as part of an answer.
func TestStreamIsEmptyOnlyWithoutOutputOrAReason(t *testing.T) {
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })

	const role = `{"id":"c1","choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}`
	const usage = `{"id":"c1","choices":[],"usage":{"prompt_tokens":7,"completion_tokens":0,"total_tokens":7}}`
	delta := func(fields string) string { return `{"id":"c1","choices":[{"index":0,"delta":{` + fields + `}}]}` }
	finish := func(reason string) string {
		return `{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"` + reason + `"}]}`
	}
	const created = `{"type":"response.created","response":{"id":"r1","status":"in_progress","output":[],"completed_at":null}}`
	const inputUsage = `"usage":{"input_tokens":7,"output_tokens":0,"total_tokens":7}`
	for _, path := range []struct {
		name    string
		format  types.RelayFormat
		mode    int
		handler func(*gin.Context, *relaycommon.RelayInfo, *http.Response) (*dto.Usage, *types.NewAPIError)
		streams map[bool]map[string][]string // empty -> name -> chunks
	}{
		{"chat", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, OaiStreamHandler, map[bool]map[string][]string{
			true: {
				"usage alone":             {usage},
				"role, stop, usage":       {role, finish("stop"), usage},
				"tool_calls without one":  {delta(`"tool_calls":[],"content":null`), finish("tool_calls"), usage},
				"untyped error and usage": {`{"error":{"message":"unavailable"}}`, usage},
			},
			false: {
				"text":                   {delta(`"content":"hello"`), finish("stop"), usage},
				"text after early usage": {usage, delta(`"content":"hello"`), finish("stop"), usage},
				"reasoning":              {delta(`"reasoning_content":"thinking"`), finish("stop"), usage},
				"tool call":              {delta(`"tool_calls":[{"index":0,"id":"t1","type":"function","function":{"name":"shell","arguments":""}}]`), finish("tool_calls"), usage},
				"unknown field":          {delta(`"audio":{"data":"payload"}`), finish("stop"), usage},
				"unreadable chunk":       {`{"choices":`, usage},
				"limit reached":          {role, finish("length"), usage},
				"content filter":         {role, finish("content_filter"), usage},
			},
		}},
		{"responses", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, OaiResponsesStreamHandler, map[bool]map[string][]string{
			true: {
				"status events alone":      {created, `{"type":"response.in_progress","response":{"id":"r1","status":"in_progress"}}`},
				"completed, nothing in it": {created, `{"type":"response.completed","response":{"status":"completed","output":[],` + inputUsage + `}}`},
				"done, nothing in it":      {created, `{"type":"response.done","response":{"status":"completed",` + inputUsage + `}}`},
				"untyped error":            {created, `{"error":{"message":"unavailable"}}`},
			},
			false: {
				"text":                     {created, `{"type":"response.output_text.delta","delta":"hello"}`},
				"output at the end only":   {created, `{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"hello"}]}],` + inputUsage + `}}`},
				"output in a status event": {`{"type":"response.in_progress","response":{"output":[{"type":"reasoning"}]}}`},
				"tool call":                {created, `{"type":"response.output_item.done","item":{"type":"function_call","name":"shell"}}`},
				"image":                    {created, `{"type":"response.image_generation_call.partial_image","partial_image_b64":"image"}`},
				"unknown event":            {created, `{"type":"response.hologram.delta","delta":"payload"}`},
				"untyped payload":          {created, `{"delta":"payload"}`},
				"unreadable event":         {created, `{"type":`},
				"limit reached":            {created, `{"type":"response.incomplete","response":{"status":"incomplete",` + inputUsage + `}}`},
				"failed":                   {created, `{"type":"response.failed","response":{"status":"failed",` + inputUsage + `}}`},
				"cancelled":                {created, `{"type":"response.cancelled","response":{"status":"cancelled",` + inputUsage + `}}`},
			},
		}},
	} {
		for empty, streams := range path.streams {
			for name, chunks := range streams {
				t.Run(path.name+"/"+name, func(t *testing.T) {
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
					info := &relaycommon.RelayInfo{
						OriginModelName: "gpt-4o", RelayFormat: path.format, RelayMode: path.mode, IsStream: true, DisablePing: true, StartTime: time.Now(),
						ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "gpt-4o"},
					}
					_, apiErr := path.handler(c, info, &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(sse(chunks...)))})
					require.Nil(t, apiErr)
					assert.Equal(t, empty, info.StreamStatus.Empty())
				})
			}
		}
	}
}
