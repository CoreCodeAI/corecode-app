package relay

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"

	"github.com/gin-gonic/gin"
)

func ClaudeHelper(c *gin.Context, info *relaycommon.RelayInfo) (newAPIError *types.NewAPIError) {

	info.InitChannelMeta(c)

	claudeReq, ok := info.Request.(*dto.ClaudeRequest)

	if !ok {
		return types.NewErrorWithStatusCode(fmt.Errorf("invalid request type, expected *dto.ClaudeRequest, got %T", info.Request), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}

	stopOutboundBuild := service.TimeOutboundBuild(c)
	passThrough := model_setting.GetGlobalSettings().PassThroughRequestEnabled || info.ChannelSetting.PassThroughBodyEnabled
	var request *dto.ClaudeRequest
	if passThrough {
		// The received body goes upstream unchanged, so this copy is never
		// sent. The steps below only assign its top-level fields (model,
		// system), which a shallow copy keeps off info.Request.
		shallow := *claudeReq
		request = &shallow
	} else {
		copied, err := common.DeepCopy(claudeReq)
		if err != nil {
			return types.NewError(fmt.Errorf("failed to copy request to ClaudeRequest: %w", err), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
		}
		request = copied
	}

	err := helper.ModelMappedHelper(c, info, request)
	if err != nil {
		return types.NewError(err, types.ErrorCodeChannelModelMappedError, types.ErrOptionWithSkipRetry())
	}
	if err := helper.ApplyReasoningModelSuffix(c, info, request); err != nil {
		return newConvertRequestFailedError(c, info, err)
	}

	adaptor := GetAdaptor(info.ApiType)
	if adaptor == nil {
		return types.NewError(fmt.Errorf("invalid api type: %d", info.ApiType), types.ErrorCodeInvalidApiType, types.ErrOptionWithSkipRetry())
	}
	adaptor.Init(info)
	// Each attempt decides the ttl beta afresh: a retry on another channel
	// must not inherit the previous attempt's rewrite.
	common.SetContextKey(c, constant.ContextKeyClaudeDefaultCacheTTL, false)
	c.Set(service.DefaultCacheTTLLogKey, "")

	if info.ChannelSetting.SystemPrompt != "" {
		if request.System == nil {
			request.SetStringSystem(info.ChannelSetting.SystemPrompt)
		} else if info.ChannelSetting.SystemPromptOverride {
			common.SetContextKey(c, constant.ContextKeySystemPromptOverride, true)
			if request.IsStringSystem() {
				existing := strings.TrimSpace(request.GetStringSystem())
				if existing == "" {
					request.SetStringSystem(info.ChannelSetting.SystemPrompt)
				} else {
					request.SetStringSystem(info.ChannelSetting.SystemPrompt + "\n" + existing)
				}
			} else {
				systemContents := request.ParseSystem()
				newSystem := dto.ClaudeMediaMessage{Type: dto.ContentTypeText}
				newSystem.SetText(info.ChannelSetting.SystemPrompt)
				if len(systemContents) == 0 {
					request.System = []dto.ClaudeMediaMessage{newSystem}
				} else {
					request.System = append([]dto.ClaudeMediaMessage{newSystem}, systemContents...)
				}
			}
		}
	}

	// Messages carries no Chat Completions web_search_options, so only
	// model_patterns can convert it.
	if !passThrough &&
		service.ShouldChatCompletionsUseResponsesGlobal(info.ChannelId, info.ChannelType, info.OriginModelName, false) {
		usage, newApiErr := textRequestViaResponses(c, info, adaptor, request)
		if newApiErr != nil {
			return newApiErr
		}

		service.PostTextConsumeQuota(c, info, usage, nil)
		return nil
	}

	var requestBody io.Reader
	// sentBody is what goes upstream, kept so a refusal of its thinking
	// signatures can be resent without them.
	var sentBody common.ReplayableBody
	// bodyBeforeRewrite is the body as it stood before the relay wrote any
	// breakpoint of its own, kept until the upstream answers so a rejection of
	// those breakpoints can be resent without them.
	var bodyBeforeRewrite []byte
	if passThrough {
		storage, err := common.GetBodyStorage(c)
		if err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		if newAPIError = requestplugin.PassThrough(c, info, storage); newAPIError != nil {
			return newAPIError
		}
		sentBody = common.NewReplayableBodyReader(storage)
		requestBody = sentBody
	} else {
		convertedRequest, err := adaptor.ConvertClaudeRequest(c, info, request)
		if err != nil {
			return newConvertRequestFailedError(c, info, err)
		}
		relaycommon.AppendRequestConversionFromRequest(info, convertedRequest)
		jsonData, err := common.Marshal(convertedRequest)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}

		// remove disabled fields for Claude API
		jsonData, err = relaycommon.RemoveDisabledFields(jsonData, info.ChannelOtherSettings, info.ChannelSetting.PassThroughBodyEnabled)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}

		if jsonData, newAPIError = requestplugin.Outbound(c, info, jsonData); newAPIError != nil {
			return newAPIError
		}
		// apply param override
		if len(info.ParamOverride) > 0 {
			jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
			if err != nil {
				return newAPIErrorFromParamOverride(err)
			}
		}
		claudeSettings := model_setting.GetClaudeSettings()
		// Only an upstream that really keeps a 1-hour breakpoint for an hour
		// is worth sending one to. Anthropic does, and so do some resellers;
		// others bill the 1-hour write price for an entry they still drop
		// after 5 minutes, where an hour costs 1.6x the write and buys
		// nothing. The channel says which it is, and the two rules below
		// split on it.
		oneHourUpstream := info.ChannelOtherSettings.PromptCacheTTL1h
		// Inject cache_control breakpoints for clients that send none. Models
		// that cache only where the body asks them to, claude-opus-5 among
		// them, otherwise bill every turn uncached. It runs before the ttl
		// rules so the injected breakpoints take their ttl too, and
		// only above 1 k estimated tokens: a smaller body writes more cache
		// than it reads back. A body that already carries any breakpoint is
		// left as sent.
		if info.ChannelType == constant.ChannelTypeAnthropic && info.IsStream &&
			claudeSettings.InjectPromptCacheBreakpoints &&
			info.GetEstimatePromptTokens() >= 1000 {
			if injected, changed := relaycommon.InjectPromptCacheBreakpoints(jsonData); changed {
				bodyBeforeRewrite = jsonData
				jsonData = injected
			}
		}
		// Claude Code's breakpoints default to 5 minutes, which a pause while
		// a task runs outlasts; give a prompt from the threshold 1 hour unless
		// the client chose. A non-stream request is skipped: Claude Code sends
		// those for auto mode checks, whose cache writes are never read back.
		// A 1h breakpoint does not read a prefix written only under 5m, so a
		// conversation crossing a non-zero threshold rewrites its prefix once;
		// a threshold of 0 gives 1 hour from the first turn and never switches.
		// It runs after the param override, so a ttl an operator's override
		// wrote counts as the client's choice. A client that sends
		// X-CoreCode-Cache-TTL: 5m keeps its bare breakpoints, the only way
		// Claude Code can choose 5 minutes.
		if info.ChannelType == constant.ChannelTypeAnthropic && oneHourUpstream && info.IsStream &&
			claudeSettings.DefaultPromptCacheTTL == "1h" &&
			info.GetEstimatePromptTokens() >= claudeSettings.DefaultPromptCacheTTLMinTokens {
			if rewritten, changed := relaycommon.DefaultPromptCacheTTL(jsonData, claudeSettings.DefaultPromptCacheTTL); changed {
				// Decided only once the body has bare breakpoints, so the log
				// never reads client_5m for a body that set its own ttl.
				if relaycommon.ClientKeepsFiveMinuteCacheTTL(c.Request.Header) {
					c.Set(service.DefaultCacheTTLLogKey, "client_5m")
				} else {
					if bodyBeforeRewrite == nil {
						bodyBeforeRewrite = jsonData
					}
					jsonData = rewritten
					common.SetContextKey(c, constant.ContextKeyClaudeDefaultCacheTTL, true)
					c.Set(service.DefaultCacheTTLLogKey, claudeSettings.DefaultPromptCacheTTL)
				}
			}
		}
		// Every other Anthropic channel is pinned to 5 minutes, the duration
		// its upstream gives. This overrides a client that asked for an hour:
		// the hour would not arrive, and the customer's bill follows the
		// usage the upstream reports for what the relay sent. A body whose
		// breakpoints are already bare is sent unchanged, since bare is 5
		// minutes, so the common Claude Code request keeps its exact bytes.
		// Non-streamed requests are pinned too: an explicit 1h costs the
		// 1-hour write price there as well. The same option switches this
		// off, leaving the body as the client sent it.
		if info.ChannelType == constant.ChannelTypeAnthropic && !oneHourUpstream &&
			claudeSettings.DefaultPromptCacheTTL == "1h" {
			if pinned, changed := relaycommon.PinPromptCacheTTL(jsonData, "5m"); changed {
				if bodyBeforeRewrite == nil {
					bodyBeforeRewrite = jsonData
				}
				jsonData = pinned
				c.Set(service.DefaultCacheTTLLogKey, "pinned_5m")
			}
		}

		if newAPIError = requestplugin.Egress(c, info, jsonData); newAPIError != nil {
			return newAPIError
		}

		logger.LogDebug(c, "requestBody: %s", jsonData)
		body, closer, err := relaycommon.NewOutboundJSONBody(jsonData)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		defer closer.Close()
		jsonData = nil
		sentBody = body
		requestBody = body
	}

	// A conversation an upstream already refused for its thinking signatures
	// replays the same blocks this turn; send it without them rather than
	// fail first again.
	c.Set(service.ThinkingSignatureLogKey, "")
	conversationKey := strippedConversationKey(c, claudeReq)
	if conversationKey != "" && strippedConversations.Has(conversationKey) {
		if body, closer, ok := stripThinkingBody(sentBody, -1); ok {
			defer closer.Close()
			sentBody = body
			requestBody = body
			c.Set(service.ThinkingSignatureLogKey, "pre_stripped")
			if bodyBeforeRewrite != nil {
				bodyBeforeRewrite, _ = relaycommon.StripThinkingBlocks(bodyBeforeRewrite)
			}
		}
	}

	stopOutboundBuild()

	statusCodeMappingStr := c.GetString("status_code_mapping")
	var httpResp *http.Response
	resp, err := adaptor.DoRequest(c, info, requestBody)
	if err != nil {
		return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
	}

	if resp != nil && bodyBeforeRewrite != nil && rejectsDefaultCacheTTL(resp.(*http.Response)) {
		// The upstream refused the breakpoints the relay wrote. Send the
		// client's body once more, as it came and without the beta, so the
		// relay's rewrite can never fail a request the client's own body
		// would pass.
		logger.LogWarn(c, "upstream rejected the relay's prompt cache breakpoints; resending the client's body")
		_ = resp.(*http.Response).Body.Close()
		common.SetContextKey(c, constant.ContextKeyClaudeDefaultCacheTTL, false)
		c.Set(service.DefaultCacheTTLLogKey, "rejected")
		body, closer, err := relaycommon.NewOutboundJSONBody(bodyBeforeRewrite)
		if err != nil {
			return types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
		defer closer.Close()
		sentBody = body
		resp, err = adaptor.DoRequest(c, info, body)
		if err != nil {
			return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
		}
	}
	bodyBeforeRewrite = nil

	if resp != nil && conversationKey != "" && c.GetString(service.ThinkingSignatureLogKey) == "" {
		// The upstream cannot verify a thinking block the history replays,
		// which every channel answers alike for the same body. Send it once
		// more without the thinking of the turns before the last prompt, the
		// recovery the API documents; text and tool calls stay. Later turns
		// of this conversation go without them from the start.
		if rejected, rejectedIndex := rejectsThinkingSignature(resp.(*http.Response)); rejected {
			if body, closer, ok := stripThinkingBody(sentBody, rejectedIndex); ok {
				logger.LogWarn(c, "upstream rejected a thinking signature; resending without history thinking blocks")
				_ = resp.(*http.Response).Body.Close()
				defer closer.Close()
				strippedConversations.Set(conversationKey, struct{}{})
				c.Set(service.ThinkingSignatureLogKey, "stripped")
				resp, err = adaptor.DoRequest(c, info, body)
				if err != nil {
					return types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError)
				}
			}
		}
	}

	if resp != nil {
		httpResp = resp.(*http.Response)
		info.IsStream = info.IsStream || strings.HasPrefix(httpResp.Header.Get("Content-Type"), "text/event-stream")
		if httpResp.StatusCode != http.StatusOK {
			newAPIError = service.RelayErrorHandler(c, httpResp, false)
			// reset status code 重置状态码
			service.ResetStatusCode(newAPIError, statusCodeMappingStr)
			return newAPIError
		}
	}

	usage, newAPIError := adaptor.DoResponse(c, httpResp, info)
	if newAPIError != nil {
		// reset status code 重置状态码
		service.ResetStatusCode(newAPIError, statusCodeMappingStr)
		return newAPIError
	}

	service.PostTextConsumeQuota(c, info, usage.(*dto.Usage), nil)
	return nil
}

// rejectsDefaultCacheTTL reports whether a response is a 400 about cache
// breakpoints or the extended cache ttl beta. It reads at most 64 KB of the
// body and puts what it read back in front of the rest, so a response it
// does not claim reaches the error handler unchanged.
func rejectsDefaultCacheTTL(resp *http.Response) bool {
	if resp == nil || resp.StatusCode != http.StatusBadRequest || resp.Body == nil {
		return false
	}
	head, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(head), resp.Body), resp.Body}
	text := string(head)
	return strings.Contains(text, "cache_control") || strings.Contains(text, relaycommon.ExtendedCacheTTLBeta)
}
