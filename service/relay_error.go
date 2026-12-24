package service

import (
	"fmt"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
)

// RelayAttemptsExhausted checks the request-wide channel trail, which survives
// an auto-group change that resets the group's priority index.
func RelayAttemptsExhausted(c *gin.Context) bool {
	limit := RequestPolicy(c).RelayMaxAttempts
	return limit > 0 && len(c.GetStringSlice("use_channel")) >= limit
}

// DecideRelayRetry is the single retry decision for relay attempts. The reason
// is recorded in the request policy decision events of the log details.
func DecideRelayRetry(c *gin.Context, err *types.NewAPIError, retryTimes int) PolicyDecision {
	if err == nil {
		return PolicyDecision{Action: "stop", Reason: "request_completed", Source: "system"}
	}
	if ShouldSkipRetryAfterChannelAffinityFailure(c) {
		source := RequestPolicy(c).SessionModeSource
		if source == "" {
			source = "session_rule"
		}
		return PolicyDecision{Action: "stop", Reason: "strict_session", Source: source}
	}
	if GetChannelConstraints(c).SuppressesRetry() {
		return PolicyDecision{Action: "stop", Reason: "pinned_channel", Source: "channel_constraint"}
	}
	if RelayAttemptsExhausted(c) {
		return PolicyDecision{Action: "stop", Reason: "attempt_budget_exhausted", Source: "global"}
	}
	if types.IsChannelError(err) {
		return PolicyDecision{Action: "retry", Reason: "channel_error", Source: "system"}
	}
	if types.IsSkipRetryError(err) {
		return PolicyDecision{Action: "stop", Reason: "non_retryable_error", Source: "system"}
	}
	if retryTimes <= 0 {
		return PolicyDecision{Action: "stop", Reason: "attempt_budget_exhausted", Source: "global"}
	}
	code := err.StatusCode
	if code >= 200 && code < 300 {
		return PolicyDecision{Action: "stop", Reason: "system_retry_exclusion", Source: "system"}
	}
	if code < 100 || code > 599 {
		return PolicyDecision{Action: "retry", Reason: "unrecognized_status", Source: "system"}
	}
	if operation_setting.IsAlwaysSkipRetryCode(err.GetErrorCode()) || operation_setting.IsAlwaysSkipRetryStatusCode(code) {
		return PolicyDecision{Action: "stop", Reason: "system_retry_exclusion", Source: "system"}
	}
	if operation_setting.ShouldRetryByStatusCode(code) {
		return PolicyDecision{Action: "retry", Reason: "retry_status_matched", Source: "global"}
	}
	return PolicyDecision{Action: "stop", Reason: "status_not_retryable", Source: "global"}
}

// UpstreamHasNoChannel reports an upstream gateway that answered it has no
// channel for the model: a 503 with code model_not_found, which new-api and
// one-api send when the group they were asked for is empty. The answer does
// not change within a request's retries; from 2026-11-14 to 11-21 none of the
// 2,926 retries after it on the same channel succeeded. This gateway's own
// "no available channel" is decided before the relay loop and never reaches it.
func UpstreamHasNoChannel(err *types.NewAPIError) bool {
	return err != nil && err.StatusCode == http.StatusServiceUnavailable && err.GetErrorCode() == types.ErrorCodeModelNotFound
}

func ShouldRetryRelayError(c *gin.Context, openaiErr *types.NewAPIError, retryTimes int) bool {
	return DecideRelayRetry(c, openaiErr, retryTimes).Action == "retry"
}

// autoDisableRequested reports whether a failed relay request should disable its channel. A request
// that used its token's upstream key says nothing about the shared channel, so it never does.
func autoDisableRequested(c *gin.Context, channelError types.ChannelError, err *types.NewAPIError) bool {
	return ShouldDisableChannel(err) && channelError.AutoBan && !common.GetContextKeyBool(c, constant.ContextKeyChannelUpstreamKeyUsed)
}

func ProcessChannelError(c *gin.Context, channelError types.ChannelError, err *types.NewAPIError, relayInfo *relaycommon.RelayInfo, adminOnly bool) {
	if err == nil {
		return
	}
	upstreamURLs := common.UpstreamAddresses(c)
	logger.LogError(c, common.LogText("channel error (channel #%d, status code: %d): %s", channelError.ChannelId, err.StatusCode, common.LocalLogPreview(err.MaskSensitiveErrorWithStatusCode(upstreamURLs...))))
	if autoDisableRequested(c, channelError, err) {
		reason := err.MaskSensitiveErrorWithStatusCode(upstreamURLs...)
		gopool.Go(func() {
			DisableChannel(channelError, reason)
		})
	}

	RecordRelayErrorLog(c, channelError.ChannelId, err, relayInfo, adminOnly)
}

// RecordRelayErrorLog writes the error log of a failed relay request when
// error logs are on. channelId is 0 for a request that reached no channel.
func RecordRelayErrorLog(c *gin.Context, channelId int, err *types.NewAPIError, relayInfo *relaycommon.RelayInfo, adminOnly bool) {
	if !constant.ErrorLogEnabled || !types.IsRecordErrorLog(err) {
		return
	}
	userId := c.GetInt("id")
	tokenName := c.GetString("token_name")
	modelName := c.GetString("original_model")
	tokenId := c.GetInt("token_id")
	userGroup := c.GetString("group")
	other := model.NewLogOther()
	if c.Request != nil && c.Request.URL != nil {
		other.SetPublic("request_path", c.Request.URL.Path)
	}
	other.SetPublic("error_type", err.GetErrorType())
	other.SetPublic("error_code", err.GetErrorCode())
	other.SetPublic("status_code", err.StatusCode)
	AppendRelayLogAdminInfo(c, relayInfo, other)
	appendRequestPluginRecord(relayInfo, other)
	AppendResponseModelLogInfo(relayInfo, other)
	AppendTaskPluginContextAuditInfo(c, other)
	startTime := common.GetContextKeyTime(c, constant.ContextKeyRequestStartTime)
	if startTime.IsZero() {
		startTime = time.Now()
	}
	useTimeSeconds := int(time.Since(startTime).Seconds())
	model.RecordErrorLog(c, userId, channelId, modelName, tokenName, err.MaskSensitiveErrorWithStatusCode(common.UpstreamAddresses(c)...), tokenId, useTimeSeconds, common.GetContextKeyBool(c, constant.ContextKeyIsStream), userGroup, other, adminOnly)
}

// RecordNoChannelErrorLog records a request turned away because no channel of
// its group serves its model: one error log on channel 0, which the site
// insights count as a failure the customer saw and keep out of every channel's
// figures. A model no channel lists at all is the customer's mistake and is
// not recorded, so a caller cannot grow the logs table with made-up model
// names. The check runs with or without the channel cache: the cache-free
// path is one indexed count on the abilities table, which a refusal can afford.
func RecordNoChannelErrorLog(c *gin.Context, modelName, group string, statusCode int) {
	recordRefusalErrorLog(c, modelName, group, statusCode, model.ErrorNoChannel, model.NoChannelErrorContent(statusCode, group))
}

// RecordNewConversationErrorLog records a conversation refused before any
// channel was tried because its history belongs to a channel the group has no
// record of. It is not a no_channel log: the group serves the model, and
// relay-watch pages a group outage on those.
func RecordNewConversationErrorLog(c *gin.Context, modelName, group string, statusCode int) {
	code := string(types.ErrorCodeNewConversationRequired)
	recordRefusalErrorLog(c, modelName, group, statusCode, code,
		fmt.Sprintf("status_code=%d, %s: signed history has no owning channel in group %s", statusCode, code, group))
}

// recordRefusalErrorLog writes the error log of a request refused before any
// channel was tried, on channel 0.
func recordRefusalErrorLog(c *gin.Context, modelName, group string, statusCode int, code, content string) {
	if !constant.ErrorLogEnabled || !model.IsModelListed(modelName) {
		return
	}
	other := model.NewLogOther()
	if c.Request != nil && c.Request.URL != nil {
		other.SetPublic("request_path", c.Request.URL.Path)
	}
	other.SetPublic("error_type", types.ErrorTypeNewAPIError)
	other.SetPublic("error_code", code)
	other.SetPublic("status_code", statusCode)
	model.RecordErrorLog(c, c.GetInt("id"), 0, modelName, c.GetString("token_name"), content,
		c.GetInt("token_id"), 0, false, group, other, false)
}
