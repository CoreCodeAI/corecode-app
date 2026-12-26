package claude

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The stop reason, not message_stop, is what finishes a Claude answer: a client
// has the whole answer once it arrives.
func TestClaudeResponsesStreamIsCutOffOnlyBeforeTheStopReason(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousTimeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = previousTimeout })

	const stopReason = `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`
	for _, tc := range []struct {
		name   string
		events []string
		cutOff bool
	}{
		{"midway", []string{fallbackMessageStart, fallbackTextStart, fallbackTextDelta}, true},
		{"after the stop reason", []string{fallbackMessageStart, fallbackTextStart, fallbackTextDelta, stopReason}, false},
		{"after the last event", []string{fallbackMessageStart, fallbackTextStart, fallbackTextDelta, stopReason, fallbackStop}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			info := &relaycommon.RelayInfo{
				OriginModelName: "claude-opus-5-5", RelayFormat: types.RelayFormatOpenAIResponses, RelayMode: relayconstant.RelayModeResponses,
				IsStream: true, DisablePing: true, StartTime: time.Now(), ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "claude-opus-5-5"},
			}
			body := io.MultiReader(strings.NewReader("data: "+strings.Join(tc.events, "\n\ndata: ")+"\n\n"), iotest.ErrReader(io.ErrUnexpectedEOF))
			usage, apiErr := ClaudeResponsesStreamHandler(c, &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(body)}, info)
			require.Nil(t, apiErr)
			assert.Equal(t, 10, usage.PromptTokens)
			assert.Equal(t, relaycommon.StreamEndReasonScannerErr, info.StreamStatus.EndReason)
			assert.Equal(t, tc.cutOff, info.StreamStatus.CutOff())
		})
	}
}
