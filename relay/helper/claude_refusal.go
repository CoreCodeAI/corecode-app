package helper

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"

	"github.com/gin-gonic/gin"
)

// ClaudeRefusal answers a Messages request the way the Messages API answers one
// it refuses before any output. It repeats a refusal the upstream already gave
// to the same request, and uses no tokens.
func ClaudeRefusal(c *gin.Context, info *relaycommon.RelayInfo, category, explanation string) {
	details := gin.H{"type": "refusal", "category": nil, "explanation": explanation}
	if category != "" {
		details["category"] = category
	}
	message := gin.H{
		"id": "msg_" + info.RequestId, "type": "message", "role": "assistant", "model": info.OriginModelName,
		"content": []any{}, "stop_reason": nil, "stop_sequence": nil,
		"usage": gin.H{"input_tokens": 0, "output_tokens": 0},
	}
	if !info.IsStream {
		message["stop_reason"], message["stop_details"] = "refusal", details
		c.JSON(http.StatusOK, message)
		return
	}
	SetEventStreamHeaders(c)
	for _, event := range []gin.H{
		{"type": "message_start", "message": message},
		{"type": "message_delta", "delta": gin.H{"stop_reason": "refusal", "stop_sequence": nil, "stop_details": details}, "usage": gin.H{"output_tokens": 0}},
		{"type": "message_stop"},
	} {
		data, err := common.Marshal(event)
		if err != nil {
			common.SysError(common.LogText("error marshalling stream response: %s", err.Error()))
			return
		}
		c.Render(-1, common.CustomEvent{Data: "event: " + event["type"].(string) + "\n"})
		c.Render(-1, common.CustomEvent{Data: "data: " + string(data)})
	}
	_ = FlushWriter(c)
}
