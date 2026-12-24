package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
)

type OpenAIError struct {
	Message  string          `json:"message"`
	Type     string          `json:"type"`
	Param    string          `json:"param"`
	Code     any             `json:"code"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
}

type ClaudeError struct {
	Type    string              `json:"type,omitempty"`
	Message string              `json:"message,omitempty"`
	Details *ClaudeErrorDetails `json:"details,omitempty"`
}

// ClaudeErrorResponse is the body Anthropic sends with an error, in its field
// order. The request ID is a field of its own: clients and support tooling
// read it there, and a message with an ID appended no longer matches the
// message the same error carries elsewhere.
type ClaudeErrorResponse struct {
	Type      string      `json:"type"`
	Error     ClaudeError `json:"error"`
	RequestID string      `json:"request_id,omitempty"`
}

func NewClaudeErrorResponse(claudeError ClaudeError, requestID string) ClaudeErrorResponse {
	return ClaudeErrorResponse{Type: "error", Error: claudeError, RequestID: requestID}
}

// ClaudeErrorDetails carries Anthropic's error.details.error_code. Only a
// message-thread code (thread_*) reaches the client: Claude Code replays
// the whole conversation when it reads one, and shows a bare 404 as a
// missing model.
type ClaudeErrorDetails struct {
	ErrorCode string `json:"error_code,omitempty"`
}

// IsClaudeThreadErrorCode reports whether code is one of Anthropic's
// message-thread error codes.
func IsClaudeThreadErrorCode(code string) bool {
	return strings.HasPrefix(code, "thread_")
}

type ErrorType string

const (
	ErrorTypeNewAPIError     ErrorType = "new_api_error"
	ErrorTypeOpenAIError     ErrorType = "openai_error"
	ErrorTypeClaudeError     ErrorType = "claude_error"
	ErrorTypeMidjourneyError ErrorType = "midjourney_error"
	ErrorTypeGeminiError     ErrorType = "gemini_error"
	ErrorTypeRerankError     ErrorType = "rerank_error"
	ErrorTypeUpstreamError   ErrorType = "upstream_error"
)

type ErrorCode string

const (
	ErrorCodeInvalidRequest         ErrorCode = "invalid_request"
	ErrorCodeSensitiveWordsDetected ErrorCode = "sensitive_words_detected"
	ErrorCodeRequestRejected        ErrorCode = "request_rejected"
	ErrorCodeRequestPluginFailed    ErrorCode = "request_plugin_failed"
	ErrorCodeResponseRejected       ErrorCode = "response_rejected"
	ErrorCodeViolationFeeGrokCSAM   ErrorCode = "violation_fee.grok.csam"

	// The violation guard rejected the request before it reached a channel.
	ErrorCodeViolationSuspended           ErrorCode = "violation_suspended"
	ErrorCodeViolationConversationBlocked ErrorCode = "violation_conversation_blocked"
	ErrorCodeViolationClientCheckBlocked  ErrorCode = "violation_client_check_blocked"
	ErrorCodeViolationModelRefusalBlocked ErrorCode = "violation_model_refusal_blocked"
	ErrorCodeRiskGateBlocked              ErrorCode = "risk_gate_blocked"

	// ErrorCodeUpstreamRefusalFallback is internal: the upstream refused the
	// request, nothing of the refusal has reached the client, and the relay
	// loop has a model and channel to ask instead. It never reaches a customer.
	ErrorCodeUpstreamRefusalFallback ErrorCode = "upstream_refusal_fallback"

	// new api error
	ErrorCodeCountTokenFailed   ErrorCode = "count_token_failed"
	ErrorCodeModelPriceError    ErrorCode = "model_price_error"
	ErrorCodeInvalidApiType     ErrorCode = "invalid_api_type"
	ErrorCodeJsonMarshalFailed  ErrorCode = "json_marshal_failed"
	ErrorCodeDoRequestFailed    ErrorCode = "do_request_failed"
	ErrorCodeGetChannelFailed   ErrorCode = "get_channel_failed"
	ErrorCodeGenRelayInfoFailed ErrorCode = "gen_relay_info_failed"

	// channel error
	ErrorCodeChannelNoAvailableKey        ErrorCode = "channel:no_available_key"
	ErrorCodeChannelParamOverrideInvalid  ErrorCode = "channel:param_override_invalid"
	ErrorCodeChannelHeaderOverrideInvalid ErrorCode = "channel:header_override_invalid"
	ErrorCodeChannelModelMappedError      ErrorCode = "channel:model_mapped_error"
	ErrorCodeChannelAwsClientError        ErrorCode = "channel:aws_client_error"
	ErrorCodeChannelInvalidKey            ErrorCode = "channel:invalid_key"
	ErrorCodeChannelResponseTimeExceeded  ErrorCode = "channel:response_time_exceeded"

	// client request error
	ErrorCodeReadRequestBodyFailed ErrorCode = "read_request_body_failed"
	ErrorCodeConvertRequestFailed  ErrorCode = "convert_request_failed"
	ErrorCodeAccessDenied          ErrorCode = "access_denied"

	// request error
	ErrorCodeBadRequestBody ErrorCode = "bad_request_body"

	// response error
	ErrorCodeReadResponseBodyFailed ErrorCode = "read_response_body_failed"
	ErrorCodeBadResponseStatusCode  ErrorCode = "bad_response_status_code"
	ErrorCodeBadResponse            ErrorCode = "bad_response"
	ErrorCodeBadResponseBody        ErrorCode = "bad_response_body"
	ErrorCodeEmptyResponse          ErrorCode = "empty_response"
	ErrorCodeAwsInvokeError         ErrorCode = "aws_invoke_error"
	ErrorCodeModelNotFound          ErrorCode = "model_not_found"
	ErrorCodePromptBlocked          ErrorCode = "prompt_blocked"

	// ErrorCodeModelNotInGroup: the key's group does not offer a model other
	// groups serve; the console offers to create a key of one of those groups.
	ErrorCodeModelNotInGroup ErrorCode = "model_not_in_group"
	// ErrorCodeModelWrongEndpoint: the model is served, but not on this path.
	ErrorCodeModelWrongEndpoint ErrorCode = "model_wrong_endpoint"
	// ErrorCodeNewConversationRequired: the conversation carries signed
	// history that no channel of the key's group is known to own, so only a
	// new conversation can go on.
	ErrorCodeNewConversationRequired ErrorCode = "new_conversation_required"

	// sql error
	ErrorCodeQueryDataError  ErrorCode = "query_data_error"
	ErrorCodeUpdateDataError ErrorCode = "update_data_error"

	// quota error
	ErrorCodeInsufficientUserQuota      ErrorCode = "insufficient_user_quota"
	ErrorCodePreConsumeTokenQuotaFailed ErrorCode = "pre_consume_token_quota_failed"
)

type NewAPIError struct {
	Err            error
	RelayError     any
	skipRetry      bool
	recordErrorLog *bool
	errorType      ErrorType
	errorCode      ErrorCode
	StatusCode     int
	Metadata       json.RawMessage
	// claudeThreadCode is an upstream thread_* code that ToClaudeError
	// returns in error.details.
	claudeThreadCode string
}

// SetClaudeThreadCode keeps an upstream message-thread error code for a
// Claude client; any other code is ignored.
func (e *NewAPIError) SetClaudeThreadCode(code string) {
	if e != nil && IsClaudeThreadErrorCode(code) {
		e.claudeThreadCode = code
	}
}

// Unwrap enables errors.Is / errors.As to work with NewAPIError by exposing the underlying error.
func (e *NewAPIError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (e *NewAPIError) GetErrorCode() ErrorCode {
	if e == nil {
		return ""
	}
	return e.errorCode
}

func (e *NewAPIError) GetErrorType() ErrorType {
	if e == nil {
		return ""
	}
	return e.errorType
}

func (e *NewAPIError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		// fallback message when underlying error is missing
		return string(e.errorCode)
	}
	return e.Err.Error()
}

func (e *NewAPIError) ErrorWithStatusCode() string {
	if e == nil {
		return ""
	}
	msg := e.Error()
	if e.StatusCode == 0 {
		return msg
	}
	if msg == "" {
		return fmt.Sprintf("status_code=%d", e.StatusCode)
	}
	return fmt.Sprintf("status_code=%d, %s", e.StatusCode, msg)
}

// fromUpstream reports an error whose text an upstream sent, as opposed to one
// this gateway worded itself. Only an upstream's wording can name a group this
// gateway must not pass on: this gateway's own messages name the group of the
// customer's own key, which the console shows.
func (e *NewAPIError) fromUpstream() bool {
	if e == nil {
		return false
	}
	return e.errorType == ErrorTypeOpenAIError || e.errorType == ErrorTypeClaudeError ||
		e.errorType == ErrorTypeGeminiError || e.errorType == ErrorTypeRerankError ||
		e.errorType == ErrorTypeUpstreamError
}

// MaskSensitiveError masks the upstream addresses of the channel that produced
// the error in the error text; see kitutil.MaskSensitiveInfo. A message an
// upstream sent also loses the group it names; see MaskGroupName.
func (e *NewAPIError) MaskSensitiveError(upstreamURLs ...string) string {
	if e == nil {
		return ""
	}
	if e.Err == nil {
		return string(e.errorCode)
	}
	errStr := e.Err.Error()
	if e.errorCode == ErrorCodeCountTokenFailed {
		return errStr
	}
	return kitutil.MaskSensitiveInfo(errStr, upstreamURLs...)
}

func (e *NewAPIError) MaskSensitiveErrorWithStatusCode(upstreamURLs ...string) string {
	if e == nil {
		return ""
	}
	msg := e.MaskSensitiveError(upstreamURLs...)
	if e.StatusCode == 0 {
		return msg
	}
	if msg == "" {
		return fmt.Sprintf("status_code=%d", e.StatusCode)
	}
	return fmt.Sprintf("status_code=%d, %s", e.StatusCode, msg)
}

func (e *NewAPIError) SetMessage(message string) {
	e.Err = errors.New(message)
}

const (
	// OpenAIInsufficientQuota is the type and code OpenAI-shaped clients
	// recognise as "out of credit".
	OpenAIInsufficientQuota = "insufficient_quota"
	// ClaudeBillingError is Anthropic's error type for a billing refusal,
	// sent with HTTP 402; Claude Code reads it as a balance problem, where a
	// 403 reads as a failed login.
	ClaudeBillingError = "billing_error"
)

// isBalanceRefusal reports whether the gateway itself refused the request for
// want of balance (HTTP 402). A 403 with the same code is a risk refusal, and
// an error an upstream sent keeps its own type.
func (e *NewAPIError) isBalanceRefusal() bool {
	return e.errorType == ErrorTypeNewAPIError && e.errorCode == ErrorCodeInsufficientUserQuota &&
		e.StatusCode == http.StatusPaymentRequired
}

// ToOpenAIError masks the upstream addresses in the message; pass those of the
// channel that produced the error, or none when no channel did.
func (e *NewAPIError) ToOpenAIError(upstreamURLs ...string) OpenAIError {
	var result OpenAIError
	switch e.errorType {
	case ErrorTypeOpenAIError:
		if openAIError, ok := e.RelayError.(OpenAIError); ok {
			result = openAIError
		}
	case ErrorTypeClaudeError:
		if claudeError, ok := e.RelayError.(ClaudeError); ok {
			result = OpenAIError{
				Message: e.Error(),
				Type:    claudeError.Type,
				Param:   "",
				Code:    e.errorCode,
			}
		}
	default:
		result = OpenAIError{
			Message: e.Error(),
			Type:    string(e.errorType),
			Param:   "",
			Code:    e.errorCode,
		}
	}
	if e.isBalanceRefusal() {
		result.Type = OpenAIInsufficientQuota
		result.Code = OpenAIInsufficientQuota
	}
	if e.errorCode != ErrorCodeCountTokenFailed {
		result.Message = kitutil.MaskSensitiveInfo(result.Message, upstreamURLs...)
	}
	if e.fromUpstream() {
		result.Message = kitutil.MaskGroupName(result.Message)
	}
	if result.Message == "" {
		result.Message = string(e.errorType)
	}
	return result
}

// ClaudeErrorTypeForStatus names the error type a Claude client reads when the
// upstream named none. Anthropic uses its own names, not the OpenAI ones, and
// reports overload as 529 rather than 503.
func ClaudeErrorTypeForStatus(statusCode int) string {
	switch statusCode {
	case http.StatusBadRequest:
		return "invalid_request_error"
	case http.StatusPaymentRequired:
		return ClaudeBillingError
	case http.StatusUnauthorized:
		return "authentication_error"
	case http.StatusForbidden:
		return "permission_error"
	case http.StatusNotFound:
		return "not_found_error"
	case http.StatusRequestEntityTooLarge:
		return "request_too_large"
	case http.StatusTooManyRequests:
		return "rate_limit_error"
	case 529:
		return "overloaded_error"
	}
	if statusCode >= 500 {
		return "api_error"
	}
	return "invalid_request_error"
}

// claudeErrorType keeps the type an upstream sent. A missing type, or one of
// this gateway's own (new_api_error, the upstream_error placeholder), becomes
// the type of the status: a Claude client knows only Anthropic's types, and
// formatting the absent code instead produced error.type "<nil>".
func (e *NewAPIError) claudeErrorType(upstreamType string) string {
	if upstreamType == "" || upstreamType == "upstream_error" || upstreamType == string(ErrorTypeNewAPIError) {
		return ClaudeErrorTypeForStatus(e.StatusCode)
	}
	return upstreamType
}

// ToClaudeError masks the upstream addresses like ToOpenAIError.
func (e *NewAPIError) ToClaudeError(upstreamURLs ...string) ClaudeError {
	var result ClaudeError
	switch e.errorType {
	case ErrorTypeOpenAIError:
		if openAIError, ok := e.RelayError.(OpenAIError); ok {
			result = ClaudeError{
				Message: e.Error(),
				Type:    e.claudeErrorType(openAIError.Type),
			}
		}
	case ErrorTypeClaudeError:
		if claudeError, ok := e.RelayError.(ClaudeError); ok {
			result = claudeError
			result.Type = e.claudeErrorType(claudeError.Type)
		}
	default:
		result = ClaudeError{
			Message: e.Error(),
			Type:    e.claudeErrorType(string(e.errorType)),
		}
	}
	if e.isBalanceRefusal() {
		result.Type = ClaudeBillingError
	}
	if e.errorCode != ErrorCodeCountTokenFailed {
		result.Message = kitutil.MaskSensitiveInfo(result.Message, upstreamURLs...)
	}
	if e.fromUpstream() {
		result.Message = kitutil.MaskGroupName(result.Message)
	}
	if result.Message == "" {
		result.Message = string(e.errorType)
	}
	result.Details = nil
	if code := e.claudeThreadCode; code != "" {
		result.Details = &ClaudeErrorDetails{ErrorCode: code}
	} else if claudeError, ok := e.RelayError.(ClaudeError); ok && claudeError.Details != nil &&
		IsClaudeThreadErrorCode(claudeError.Details.ErrorCode) {
		result.Details = &ClaudeErrorDetails{ErrorCode: claudeError.Details.ErrorCode}
	}
	return result
}

type NewAPIErrorOptions func(*NewAPIError)

func NewError(err error, errorCode ErrorCode, ops ...NewAPIErrorOptions) *NewAPIError {
	var newErr *NewAPIError
	// 保留深层传递的 new err
	if errors.As(err, &newErr) {
		for _, op := range ops {
			op(newErr)
		}
		return newErr
	}
	e := &NewAPIError{
		Err:        err,
		RelayError: nil,
		errorType:  ErrorTypeNewAPIError,
		StatusCode: http.StatusInternalServerError,
		errorCode:  errorCode,
	}
	for _, op := range ops {
		op(e)
	}
	return e
}

func NewOpenAIError(err error, errorCode ErrorCode, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	var newErr *NewAPIError
	// 保留深层传递的 new err
	if errors.As(err, &newErr) {
		if newErr.RelayError == nil {
			openaiError := OpenAIError{
				Message: newErr.Error(),
				Type:    string(errorCode),
				Code:    errorCode,
			}
			newErr.RelayError = openaiError
		}
		for _, op := range ops {
			op(newErr)
		}
		return newErr
	}
	openaiError := OpenAIError{
		Message: err.Error(),
		Type:    string(errorCode),
		Code:    errorCode,
	}
	return WithOpenAIError(openaiError, statusCode, ops...)
}

func InitOpenAIError(errorCode ErrorCode, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	openaiError := OpenAIError{
		Type: string(errorCode),
		Code: errorCode,
	}
	return WithOpenAIError(openaiError, statusCode, ops...)
}

func NewErrorWithStatusCode(err error, errorCode ErrorCode, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	e := &NewAPIError{
		Err: err,
		RelayError: OpenAIError{
			Message: err.Error(),
			Type:    string(errorCode),
		},
		errorType:  ErrorTypeNewAPIError,
		StatusCode: statusCode,
		errorCode:  errorCode,
	}
	for _, op := range ops {
		op(e)
	}

	return e
}

func WithOpenAIError(openAIError OpenAIError, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	code, ok := openAIError.Code.(string)
	if !ok {
		if openAIError.Code != nil {
			code = fmt.Sprintf("%v", openAIError.Code)
		} else {
			code = "unknown_error"
		}
	}
	if openAIError.Type == "" {
		openAIError.Type = "upstream_error"
	}
	e := &NewAPIError{
		RelayError: openAIError,
		errorType:  ErrorTypeOpenAIError,
		StatusCode: statusCode,
		Err:        errors.New(openAIError.Message),
		errorCode:  ErrorCode(code),
	}
	// OpenRouter
	if len(openAIError.Metadata) > 0 {
		openAIError.Message = fmt.Sprintf("%s (%s)", openAIError.Message, openAIError.Metadata)
		e.Metadata = openAIError.Metadata
		e.RelayError = openAIError
		e.Err = errors.New(openAIError.Message)
	}
	for _, op := range ops {
		op(e)
	}
	return e
}

func WithClaudeError(claudeError ClaudeError, statusCode int, ops ...NewAPIErrorOptions) *NewAPIError {
	if claudeError.Type == "" {
		claudeError.Type = "upstream_error"
	}
	e := &NewAPIError{
		RelayError: claudeError,
		errorType:  ErrorTypeClaudeError,
		StatusCode: statusCode,
		Err:        errors.New(claudeError.Message),
		errorCode:  ErrorCode(claudeError.Type),
	}
	for _, op := range ops {
		op(e)
	}
	return e
}

func IsChannelError(err *NewAPIError) bool {
	if err == nil {
		return false
	}
	return strings.HasPrefix(string(err.errorCode), "channel:")
}

func IsSkipRetryError(err *NewAPIError) bool {
	if err == nil {
		return false
	}

	return err.skipRetry
}

func ErrOptionWithSkipRetry() NewAPIErrorOptions {
	return func(e *NewAPIError) {
		e.skipRetry = true
	}
}

func ErrOptionWithNoRecordErrorLog() NewAPIErrorOptions {
	return func(e *NewAPIError) {
		e.recordErrorLog = kitutil.GetPointer(false)
	}
}

func ErrOptionWithStatusCode(statusCode int) NewAPIErrorOptions {
	return func(e *NewAPIError) {
		e.StatusCode = statusCode
	}
}

func ErrOptionWithHideErrMsg(replaceStr string) NewAPIErrorOptions {
	return func(e *NewAPIError) {
		if kitutil.Debug.Load() {
			fmt.Printf("ErrOptionWithHideErrMsg: %s, origin error: %s", replaceStr, e.Err)
		}
		e.Err = errors.New(replaceStr)
	}
}

func IsRecordErrorLog(e *NewAPIError) bool {
	if e == nil {
		return false
	}
	if e.recordErrorLog == nil {
		// default to true if not set
		return true
	}
	return *e.recordErrorLog
}
