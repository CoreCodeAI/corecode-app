package middleware

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	pluginruntime "github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

func abortWithOpenAiMessage(c *gin.Context, statusCode int, message string, code ...types.ErrorCode) {
	codeStr := ""
	if len(code) > 0 {
		codeStr = string(code[0])
	}
	userId := c.GetInt("id")
	_, preparedPluginRoute := c.Get(pluginruntime.ContextKeyRouteRequest)
	if !preparedPluginRoute || !RespondTaskPluginError(c, &dto.TaskError{
		Code:       codeStr,
		Message:    message,
		StatusCode: statusCode,
	}) {
		if isClaudeMessagesRequest(c) {
			// An Anthropic client parses only Anthropic's error body; an
			// OpenAI-shaped one reaches it as an unreadable error.
			c.JSON(statusCode, types.NewClaudeErrorResponse(types.ClaudeError{
				Type:    types.ClaudeErrorTypeForStatus(statusCode),
				Message: message,
			}, c.GetString(common.RequestIdKey)))
		} else {
			c.JSON(statusCode, gin.H{
				"error": gin.H{
					"message": common.MessageWithRequestId(message, c.GetString(common.RequestIdKey)),
					"type":    "new_api_error",
					"code":    codeStr,
				},
			})
		}
	}
	c.Abort()
	// A body that could not be read is logged with how far the upload got, so
	// an aborted upload can be told apart from a slow one.
	if read, ok := common.GetRequestBodyRead(c); ok && read.Error != "" {
		logger.LogError(c.Request.Context(), common.LogText("user %d | %s | body read %d bytes of content-length %d in %d ms",
			userId, message, read.Bytes, read.ContentLength, read.ReadMs))
		return
	}
	logger.LogError(c.Request.Context(), common.LogText("user %d | %s", userId, message))
}

// invalidRequestStatus is the status of a request whose body could not be
// read or parsed: 413 when the body exceeds MAX_REQUEST_BODY_MB, else 400.
func invalidRequestStatus(err error) int {
	if common.IsRequestBodyTooLargeError(err) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}

func abortWithMidjourneyMessage(c *gin.Context, statusCode int, code int, description string) {
	c.JSON(statusCode, gin.H{
		"description": description,
		"type":        "new_api_error",
		"code":        code,
	})
	c.Abort()
	logger.LogError(c.Request.Context(), description)
}
