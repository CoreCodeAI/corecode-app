package service

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// PublicRelayError builds the client reply without changing the error used for
// retry, reporting and operator logs. Provider fields (even code and type) can
// contain arbitrary routing details. Only local refusals carry their own text.
func PublicRelayError(c *gin.Context, err *types.NewAPIError) *types.NewAPIError {
	if err.GetErrorType() == types.ErrorTypeNewAPIError {
		switch err.GetErrorCode() {
		case types.ErrorCodeInvalidRequest:
			if err.StatusCode == http.StatusBadRequest || err.StatusCode == http.StatusConflict {
				return err
			}
		case types.ErrorCodeBadRequestBody, types.ErrorCodeReadRequestBodyFailed,
			types.ErrorCodeInsufficientUserQuota, types.ErrorCodePreConsumeTokenQuotaFailed,
			types.ErrorCodeSensitiveWordsDetected,
			types.ErrorCodeRequestRejected, types.ErrorCodeResponseRejected, types.ErrorCodeRequestPluginFailed,
			types.ErrorCodeViolationSuspended, types.ErrorCodeViolationConversationBlocked,
			types.ErrorCodeViolationClientCheckBlocked, types.ErrorCodeViolationModelRefusalBlocked, types.ErrorCodeRiskGateBlocked:
			return err
		}
	}
	status := err.StatusCode
	code := "server_error"
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		code = "invalid_request_error"
	case http.StatusNotFound:
		code = "not_found_error"
	case http.StatusRequestEntityTooLarge:
		code = "request_too_large"
	case http.StatusTooManyRequests, 529:
		code = "rate_limit_error"
	}
	message := PublicFailureMessage(c, status)
	if status == http.StatusBadRequest && err.GetErrorCode() == "context_length_exceeded" {
		code = "context_length_exceeded"
		message = i18n.T(c, i18n.MsgRelayTooLarge)
	}
	if status == http.StatusBadRequest && invalidThinkingSignature(err.Error()) {
		message = i18n.TBilingual(c, i18n.MsgRelayThinkingSignatureHint)
	}
	if UpstreamRefusesForeignTurn(err) {
		code = string(types.ErrorCodeNewConversationRequired)
		message = i18n.T(c, i18n.MsgDistributorNewConversation, map[string]any{"Group": common.GetContextKeyString(c, constant.ContextKeyUsingGroup)})
	}
	out := types.WithOpenAIError(types.OpenAIError{Message: message, Type: types.ClaudeErrorTypeForStatus(status), Code: code}, status)
	if status == http.StatusNotFound {
		// Claude Code replays the conversation instead of treating a missing
		// thread as a missing model. Never copy an arbitrary thread_* suffix.
		if details := err.ToClaudeError().Details; details != nil && types.IsClaudeThreadErrorCode(details.ErrorCode) {
			out.SetClaudeThreadCode("thread_not_found")
		}
	}
	return out
}

func PublicFailureMessage(c *gin.Context, status int) string {
	key := i18n.MsgRelayUnavailable
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusNotFound:
		key = i18n.MsgRelayInvalidInput
	case http.StatusRequestEntityTooLarge:
		key = i18n.MsgRelayTooLarge
	case http.StatusTooManyRequests, 529:
		key = i18n.MsgRelayGroupUpstreamSaturated
	}
	return i18n.T(c, key)
}

// OpenAI clients read the CoreCode request ID from the message rather than
// from the separate request_id field in a Claude response.
func PublicOpenAIError(c *gin.Context, err *types.NewAPIError) types.OpenAIError {
	if c == nil {
		return PublicRelayError(nil, err).ToOpenAIError()
	}
	out := PublicRelayError(c, err).ToOpenAIError(common.UpstreamAddresses(c)...)
	if id := c.GetString(common.RequestIdKey); id != "" {
		out.Message = common.MessageWithRequestId(out.Message, id)
	}
	return out
}

func invalidThinkingSignature(message string) bool {
	return strings.Contains(message, "Invalid `signature` in `") && strings.Contains(message, "thinking` block")
}

// PublicStreamEvent replaces only protocol failures, never text inside an
// output delta. Callers retain the original event for accounting and logging.
func PublicStreamEvent(c *gin.Context, data string) string {
	if !strings.Contains(data, "error") && !strings.Contains(data, "failed") && !strings.Contains(data, `\u`) {
		return data
	}
	event := gjson.Parse(data)
	kind := event.Get("type").String()
	switch kind {
	case "error", "upstream_error", "response.failed", "response.error":
	default:
		if !event.Get("error").IsObject() && event.Get("error").Type != gjson.String && !event.Get("error").Bool() &&
			event.Get("response.error").Type == gjson.Null && event.Get("status").String() != "failed" {
			return data
		}
		if kind != "response.done" && kind != "response.completed" {
			kind = "error"
		}
	}
	status := int(event.Get("status").Int())
	if status < 400 || status > 599 {
		status = http.StatusBadGateway
	}
	code := types.ErrorCodeBadResponse
	if event.Get("code").String() == "context_length_exceeded" || event.Get("error.code").String() == "context_length_exceeded" {
		code, status = "context_length_exceeded", http.StatusBadRequest
	}
	failure := PublicOpenAIError(c, types.InitOpenAIError(code, status))
	out := gin.H{}
	if kind != "" {
		out["type"] = kind
	}
	for _, key := range []string{"event_id", "stream_id", "response_id", "sequence_number"} {
		if field := event.Get(key); field.Type == gjson.String || field.Type == gjson.Number {
			out[key] = field.Value()
		}
	}
	if strings.HasPrefix(kind, "response.") && event.Get("response").IsObject() {
		response := gin.H{"id": event.Get("response.id").String(), "object": "response", "status": "failed", "error": failure}
		for _, key := range []string{"usage", "output"} {
			if field := event.Get("response." + key); field.Exists() {
				response[key] = common.RawMessage(field.Raw)
			}
		}
		out["response"] = response
	} else {
		out["error"] = failure
		if event.Get("status").Type == gjson.Number {
			out["status"] = status
		}
		if event.Get("message").Exists() {
			out["message"], out["code"] = failure.Message, failure.Code
		}
	}
	body, _ := common.Marshal(out)
	return string(body)
}
