package types

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A balance refusal is HTTP 402 and says so in each protocol's own words:
// Claude Code reads billing_error as a balance problem, where a 403 reads as a
// failed login. A 403 refusal with the same code (the newcomer-plan gate) and
// an error an upstream sent keep their types.
func TestBalanceRefusalErrorBodies(t *testing.T) {
	refused := NewErrorWithStatusCode(errors.New("out of balance"), ErrorCodeInsufficientUserQuota, http.StatusPaymentRequired,
		ErrOptionWithSkipRetry(), ErrOptionWithNoRecordErrorLog())
	assert.Equal(t, http.StatusPaymentRequired, refused.StatusCode)
	assert.True(t, IsSkipRetryError(refused))
	assert.False(t, IsRecordErrorLog(refused))

	openAI := refused.ToOpenAIError()
	assert.Equal(t, "insufficient_quota", openAI.Type)
	assert.Equal(t, "insufficient_quota", openAI.Code)
	assert.Equal(t, "out of balance", openAI.Message)

	claude := refused.ToClaudeError()
	assert.Equal(t, "billing_error", claude.Type)
	assert.Equal(t, "out of balance", claude.Message)

	gate := NewErrorWithStatusCode(errors.New("plan paused"), ErrorCodeInsufficientUserQuota, http.StatusForbidden)
	assert.Equal(t, OpenAIError{Message: "plan paused", Type: "new_api_error", Code: ErrorCodeInsufficientUserQuota}, gate.ToOpenAIError())
	// A Claude client knows only Anthropic's types; a 403 is its permission_error.
	assert.Equal(t, "permission_error", gate.ToClaudeError().Type)

	keyLimit := NewErrorWithStatusCode(errors.New("token quota"), ErrorCodePreConsumeTokenQuotaFailed, http.StatusForbidden)
	assert.Equal(t, ErrorCodePreConsumeTokenQuotaFailed, keyLimit.ToOpenAIError().Code)

	upstream := WithOpenAIError(OpenAIError{Message: "no credit", Type: "billing_hard_limit_reached", Code: "billing_hard_limit_reached"}, http.StatusPaymentRequired)
	assert.Equal(t, "billing_hard_limit_reached", upstream.ToOpenAIError().Type)
}

// An Anthropic-shaped upstream error carries error.type and no code. Claude
// clients must get that type; formatting the absent code produced "<nil>". A
// genuinely missing type is named after the status.
func TestClaudeErrorTypeComesFromTheUpstreamOrTheStatus(t *testing.T) {
	upstream := WithOpenAIError(OpenAIError{
		Message: "Claude upstream request failed with status 400: messages.1.content.0: Invalid `signature` in `thinking` block",
		Type:    "invalid_request_error",
	}, http.StatusBadRequest)
	assert.Equal(t, "invalid_request_error", upstream.ToClaudeError().Type)

	for _, tc := range []struct {
		name         string
		statusCode   int
		upstreamType string
		want         string
	}{
		{name: "400", statusCode: http.StatusBadRequest, want: "invalid_request_error"},
		{name: "401", statusCode: http.StatusUnauthorized, want: "authentication_error"},
		{name: "403", statusCode: http.StatusForbidden, want: "permission_error"},
		{name: "404", statusCode: http.StatusNotFound, want: "not_found_error"},
		{name: "413", statusCode: http.StatusRequestEntityTooLarge, want: "request_too_large"},
		{name: "429", statusCode: http.StatusTooManyRequests, want: "rate_limit_error"},
		{name: "500", statusCode: http.StatusInternalServerError, want: "api_error"},
		{name: "529", statusCode: 529, want: "overloaded_error"},
		{name: "gateway placeholder", statusCode: http.StatusBadGateway, upstreamType: "upstream_error", want: "api_error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := WithOpenAIError(OpenAIError{Message: "boom", Type: tc.upstreamType}, tc.statusCode)
			claude := err.ToClaudeError()
			assert.Equal(t, tc.want, claude.Type)
			assert.NotEqual(t, "<nil>", claude.Type)
		})
	}
}

// A message an upstream sent loses the group it names before the client reads
// it: a supplier's group name tells the customer what the supplier sells. An
// error this gateway worded itself keeps its group, which is the customer's
// own.
func TestUpstreamGroupNameStaysInsideTheGateway(t *testing.T) {
	upstream := WithOpenAIError(OpenAIError{
		Message: "No available channel for model claude-opus-5-5 under group Claude 真0注入开透传-可蒸馏-特殊 (distributor)",
		Type:    "new_api_error",
		Code:    "model_not_found",
	}, http.StatusServiceUnavailable)
	assert.Equal(t, "No available channel for model claude-opus-5-5 (distributor)", upstream.ToOpenAIError().Message)
	assert.Equal(t, "No available channel for model claude-opus-5-5 (distributor)", upstream.ToClaudeError().Message)

	local := NewErrorWithStatusCode(errors.New("No available channel for model gpt-6 under group auto (retry)"),
		ErrorCodeGetChannelFailed, http.StatusServiceUnavailable)
	assert.Equal(t, "No available channel for model gpt-6 under group auto (retry)", local.ToOpenAIError().Message,
		"this gateway's own message names the customer's own group")
}
