package service

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

func GetChannelConstraints(c *gin.Context) *dto.ChannelConstraints {
	if c == nil {
		return &dto.ChannelConstraints{}
	}
	if existing, ok := common.GetContextKeyType[*dto.ChannelConstraints](c, constant.ContextKeyChannelConstraints); ok && existing != nil {
		return existing
	}
	constraints := &dto.ChannelConstraints{}
	common.SetContextKey(c, constant.ContextKeyChannelConstraints, constraints)
	return constraints
}

func AppendTaskPluginIdentityFilter(c *gin.Context, pluginKey string) {
	if c == nil {
		return
	}
	channelTypes, pluginKeys := pinnedTaskPluginIdentities(c, pluginKey)
	filter := dto.ChannelFilter{
		Kind:                   dto.FilterTaskPluginIdentity,
		TaskPluginKey:          pluginKey,
		TaskPluginChannelTypes: channelTypes,
		TaskPluginKeys:         pluginKeys,
	}
	if c.Request != nil && c.Request.URL != nil {
		// An ordinary request may run on a plugin channel whose relay routes serve its path.
		filter.RequestPath = c.Request.URL.Path
	}
	GetChannelConstraints(c).AddFilter(filter)
}

type RetryParam struct {
	Ctx          *gin.Context
	TokenGroup   string
	ModelName    string
	RequestPath  string
	Retry        *int
	resetNextTry bool
}

func (p *RetryParam) GetRetry() int {
	if p.Retry == nil {
		return 0
	}
	return *p.Retry
}

func (p *RetryParam) SetRetry(retry int) {
	p.Retry = &retry
}

func (p *RetryParam) IncreaseRetry() {
	if p.resetNextTry {
		p.resetNextTry = false
		return
	}
	if p.Retry == nil {
		p.Retry = new(int)
	}
	*p.Retry++
}

func (p *RetryParam) ResetRetryNextTry() {
	p.resetNextTry = true
}

// CacheGetRandomSatisfiedChannel tries to get a random channel that satisfies the requirements.
// 尝试获取一个满足要求的随机渠道。
//
// For "auto" tokenGroup with cross-group Retry enabled:
// 对于启用了跨分组重试的 "auto" tokenGroup：
//
//   - Each group will exhaust all its priorities before moving to the next group.
//     每个分组会用完所有优先级后才会切换到下一个分组。
//
//   - Uses ContextKeyAutoGroupIndex to track current group index.
//     使用 ContextKeyAutoGroupIndex 跟踪当前分组索引。
//
//   - Uses ContextKeyAutoGroupRetryIndex to track the global Retry count when current group started.
//     使用 ContextKeyAutoGroupRetryIndex 跟踪当前分组开始时的全局重试次数。
//
//   - priorityRetry = Retry - startRetryIndex, represents the priority level within current group.
//     priorityRetry = Retry - startRetryIndex，表示当前分组内的优先级级别。
//
//   - When GetRandomSatisfiedChannel returns nil (priorities exhausted), moves to next group.
//     当 GetRandomSatisfiedChannel 返回 nil（优先级用完）时，切换到下一个分组。
//
// Example flow (2 groups, each with 2 priorities, RetryTimes=3):
// 示例流程（2个分组，每个有2个优先级，RetryTimes=3）：
//
//	Retry=0: GroupA, priority0 (startRetryIndex=0, priorityRetry=0)
//	         分组A, 优先级0
//
//	Retry=1: GroupA, priority1 (startRetryIndex=0, priorityRetry=1)
//	         分组A, 优先级1
//
//	Retry=2: GroupA exhausted → GroupB, priority0 (startRetryIndex=2, priorityRetry=0)
//	         分组A用完 → 分组B, 优先级0
//
//	Retry=3: GroupB, priority1 (startRetryIndex=2, priorityRetry=1)
//	         分组B, 优先级1
//
// A retry first takes the highest priority that still has a channel the
// request has not tried; the walk above applies once every candidate was tried.
func CacheGetRandomSatisfiedChannel(param *RetryParam) (*model.Channel, string, error) {
	state := getSessionExclusiveState(param.Ctx)
	exclusiveBound := state != nil && state.Affected && state.Bound && state.ExclusiveBound
	if exclusiveBound && slices.Contains(triedChannels(param.Ctx), state.Binding.ChannelID) &&
		leaveSessionExclusiveOwner(param.Ctx, state, param.ModelName, param.TokenGroup, GetChannelConstraints(param.Ctx)) {
		exclusiveBound = false
	}
	filters := GetChannelConstraints(param.Ctx).Filters
	untried := untriedChannelFilters(param.Ctx, filters)
	affinityRetryOffset := param.Ctx.GetInt(ginKeyChannelAffinityRetryOffset)
	if exclusiveBound {
		channel, group, selectErr := selectBoundSessionExclusiveChannel(param.Ctx, state, param.ModelName, param.TokenGroup, filters)
		if selectErr != nil {
			return nil, param.TokenGroup, errors.New(selectErr.Message)
		}
		if channel == nil {
			return nil, param.TokenGroup, errors.New("session_binding_unavailable")
		}
		noteSessionExclusiveSelected(param.Ctx, channel, group)
		return channel, group, nil
	}

	if param.TokenGroup == "auto" {
		userGroup := common.GetContextKeyString(param.Ctx, constant.ContextKeyUserGroup)
		autoGroups := GetRequestAutoGroups(param.Ctx, userGroup)
		if len(autoGroups) == 0 {
			return nil, param.TokenGroup, errors.New("auto groups is not enabled")
		}

		// startGroupIndex: the group index to start searching from
		// startGroupIndex: 开始搜索的分组索引
		startGroupIndex := 0
		crossGroupRetry := common.GetContextKeyBool(param.Ctx, constant.ContextKeyTokenCrossGroupRetry)

		if lastGroupIndex, exists := common.GetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex); exists {
			if idx, ok := lastGroupIndex.(int); ok {
				startGroupIndex = idx
			}
		}

		// A later group can still serve the model after an earlier lookup fails.
		var lookupErr error
		for i := startGroupIndex; i < len(autoGroups); i++ {
			autoGroup := autoGroups[i]
			// Calculate priorityRetry for current group
			// 计算当前分组的 priorityRetry
			groupRetry := param.GetRetry()
			// A new group starts from its highest priority without the affinity offset.
			if i > startGroupIndex {
				groupRetry = 0
			}
			priorityRetry := max(groupRetry-affinityRetryOffset, 0)
			logger.LogDebug(param.Ctx, "Auto selecting group: %s, priorityRetry: %d", autoGroup, priorityRetry)

			candidate, groupErr := pickChannel(param.Ctx, autoGroup, param.ModelName, priorityRetry, filters, untried)
			if groupErr != nil {
				lookupErr = groupErr
			}
			if groupErr != nil || candidate == nil {
				// Current group has no available channel for this model, try next group
				// 当前分组没有该模型的可用渠道，尝试下一个分组
				logger.LogDebug(param.Ctx, "No available channel in group %s for model %s at priorityRetry %d, trying next group", autoGroup, param.ModelName, priorityRetry)
				// 重置状态以尝试下一个分组
				common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
				common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupRetryIndex, 0)
				// Reset retry counter so outer loop can continue for next group
				// 重置重试计数器，以便外层循环可以为下一个分组继续
				param.SetRetry(0)
				affinityRetryOffset = 0
				param.Ctx.Set(ginKeyChannelAffinityRetryOffset, 0)
				continue
			}
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroup, autoGroup)
			logger.LogDebug(param.Ctx, "Auto selected group: %s", autoGroup)
			noteSessionExclusiveSelected(param.Ctx, candidate, autoGroup)

			// Prepare state for next retry
			// 为下一次重试准备状态
			if crossGroupRetry && groupRetry >= common.RetryTimes {
				// Current group has exhausted all retries, prepare to switch to next group
				// This request still uses current group, but next retry will use next group
				// 当前分组已用完所有重试次数，准备切换到下一个分组
				// 本次请求仍使用当前分组，但下次重试将使用下一个分组
				logger.LogDebug(param.Ctx, "Current group %s retries exhausted (groupRetry=%d >= RetryTimes=%d), preparing switch to next group for next retry", autoGroup, groupRetry, common.RetryTimes)
				common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
				// Reset retry counter so outer loop can continue for next group
				// 重置重试计数器，以便外层循环可以为下一个分组继续
				param.SetRetry(0)
				param.ResetRetryNextTry()
				param.Ctx.Set(ginKeyChannelAffinityRetryOffset, 0)
			} else {
				// Stay in current group, save current state
				// 保持在当前分组，保存当前状态
				common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i)
			}
			return candidate, autoGroup, nil
		}
		return nil, param.TokenGroup, lookupErr
	}

	channel, err := pickChannel(param.Ctx, param.TokenGroup, param.ModelName, max(param.GetRetry()-affinityRetryOffset, 0), filters, untried)
	if err != nil {
		return nil, param.TokenGroup, err
	}
	if channel != nil {
		noteSessionExclusiveSelected(param.Ctx, channel, param.TokenGroup)
	}
	return channel, param.TokenGroup, nil
}

// hasUntriedChannel reports whether a retry could move to a channel the request
// has not tried. It walks the groups the way CacheGetRandomSatisfiedChannel
// does and changes no selection state. A conversation its exclusive channel owns
// has none: moving it is for good, which a slow answer does not justify.
func hasUntriedChannel(param *RetryParam) bool {
	if state := getSessionExclusiveState(param.Ctx); state != nil && state.Affected && state.Bound && state.ExclusiveBound {
		return false
	}
	groups := []string{param.TokenGroup}
	if param.TokenGroup == "auto" {
		groups = GetRequestAutoGroups(param.Ctx, common.GetContextKeyString(param.Ctx, constant.ContextKeyUserGroup))
		if current, ok := common.GetContextKeyType[int](param.Ctx, constant.ContextKeyAutoGroupIndex); ok {
			groups = groups[min(max(current, 0), len(groups)):]
		}
	}
	untried := untriedChannelFilters(param.Ctx, GetChannelConstraints(param.Ctx).Filters)
	return slices.ContainsFunc(groups, func(group string) bool {
		channel, err := model.GetRandomSatisfiedChannel(group, param.ModelName, 0, untried)
		return err == nil && channel != nil
	})
}

// untriedChannelFilters extends filters to exclude every channel the request
// has failed on. It returns nil when there is none.
func untriedChannelFilters(c *gin.Context, filters []dto.ChannelFilter) []dto.ChannelFilter {
	tried := triedChannels(c)
	if len(tried) == 0 {
		return nil
	}
	untried := slices.Clone(filters)
	for _, channelID := range tried {
		untried = append(untried, dto.ChannelFilter{Kind: dto.FilterExcludedChannel, ExcludedChannelID: channelID})
	}
	return untried
}

// pickChannel prefers a channel the request has not tried, from the highest
// priority that has one. A failed channel's peers at the same priority are
// reached before a lower priority, and a group whose every channel was tried
// still retries one by the retry index. In both passes a channel that is
// failing the model comes after the others.
func pickChannel(c *gin.Context, group, modelName string, priorityRetry int, filters, untried []dto.ChannelFilter) (*model.Channel, error) {
	if untried != nil {
		channel, err := pickSteadyChannel(c, group, modelName, 0, untried)
		if err != nil || channel != nil {
			return channel, err
		}
	}
	return pickSteadyChannel(c, group, modelName, priorityRetry, filters)
}

func pickSteadyChannel(c *gin.Context, group, modelName string, priorityRetry int, filters []dto.ChannelFilter) (*model.Channel, error) {
	filters, failing := stepAroundFailing(c, group, modelName, filters)
	recordFailingSkips(c, group, failing)
	return model.GetRandomSatisfiedChannel(group, modelName, priorityRetry, filters)
}

func pinnedTaskPluginIdentities(c *gin.Context, expected string) ([]int, []string) {
	if c == nil || expected == "" {
		return nil, nil
	}
	// A shared host endpoint and a native route several plugins declare both
	// admit a channel of any candidate.
	var generation *jsplugin.RoutingGeneration
	var candidates []*jsplugin.LoadedPlugin
	if value, exists := c.Get(jsplugin.ContextKeyPinnedEndpoint); exists {
		if pinned, ok := value.(jsplugin.PinnedEndpoint); ok && len(pinned.Candidates) > 1 {
			generation = pinned.Generation
			for _, candidate := range pinned.Candidates {
				candidates = append(candidates, candidate.Plugin)
			}
		}
	} else if value, exists := c.Get(jsplugin.ContextKeyPinnedRoute); exists {
		if pinned, ok := value.(jsplugin.PinnedRoute); ok && len(pinned.Candidates) > 1 {
			generation = pinned.Generation
			for _, candidate := range pinned.Candidates {
				candidates = append(candidates, candidate.Plugin)
			}
		}
	}
	if generation != nil {
		expectedFound := false
		channelTypes := make([]int, 0, len(candidates))
		pluginKeys := make([]string, 0, len(candidates))
		seen := make(map[int]struct{}, len(candidates))
		for _, candidate := range candidates {
			if candidate == nil {
				continue
			}
			if candidate.Meta.Key == expected {
				expectedFound = true
			}
			pluginKeys = append(pluginKeys, candidate.Meta.Key)
			for _, channelType := range candidate.Meta.ChannelTypes {
				if _, duplicate := seen[channelType]; duplicate {
					continue
				}
				seen[channelType] = struct{}{}
				channelTypes = append(channelTypes, channelType)
			}
		}
		if expectedFound {
			return channelTypes, pluginKeys
		}
	}
	value, exists := c.Get(jsplugin.ContextKeyPinnedPlugin)
	pinned, ok := value.(jsplugin.PinnedPlugin)
	if !exists || !ok || pinned.Generation == nil || pinned.Plugin == nil || pinned.Plugin.Meta.Key != expected {
		return nil, nil
	}
	channelTypes := make([]int, 0, len(pinned.Plugin.Meta.ChannelTypes))
	for _, channelType := range pinned.Plugin.Meta.ChannelTypes {
		if channelType == 0 || channelType == constant.ChannelTypeTaskPlugin {
			continue
		}
		channelTypes = append(channelTypes, channelType)
	}
	return channelTypes, []string{expected}
}

// ChannelSelectError explains why SelectChannelForRequest found no channel.
// Callers render it for their transport: the HTTP distributor localizes
// MessageID with its own helpers and the Responses WebSocket relay wraps it in
// a NewAPIError. Message is set instead of MessageID when the text is a fixed
// error code that clients match on.
type ChannelSelectError struct {
	StatusCode int
	Code       types.ErrorCode
	MessageID  string
	Params     map[string]any
	Message    string
	// FilterKind and Channel identify a candidate rejected by request filters.
	FilterKind dto.ChannelFilterKind
	Channel    *model.Channel
	// NoAvailableChannel lets the distributor log any plugins claiming the model.
	NoAvailableChannel bool
}

// affinityMayServe reports whether a session's remembered channel may serve it
// from group: always for a strict session or a request its strict channel
// holds, never while the channel is failing the model and another can take it,
// and with prefer_top_priority only while the channel is in the highest
// priority tier the group offers the model. A lower tier is a fallback: a
// session that failed over to it, or a token that last landed there, goes back
// to the higher tier on its next request. The skip is recorded in the request's
// decision log.
func affinityMayServe(c *gin.Context, group string, modelName string, channel *model.Channel, filters []dto.ChannelFilter) bool {
	channelID := channel.Id
	setting := operation_setting.GetChannelAffinitySetting()
	if holdOnStrictChannel(c, channel) || setting == nil || RequestPolicy(c).SessionMode == "strict" {
		return true
	}
	// A failing channel is no tier to go back to, so the session stays on its
	// fallback until the channel answers again.
	filters, failing := stepAroundFailing(c, group, modelName, filters)
	if slices.Contains(failing, channelID) {
		return false
	}
	if !setting.PreferTopPriority || model.IsChannelInTopPriority(group, modelName, channelID, filters) {
		recordFailingSkips(c, group, failing)
		return true
	}
	RequestPolicy(c).AddEvent(PolicyEvent{ChannelID: channelID, Group: group, Decision: PolicyDecision{Action: "skip", Reason: "below_top_priority", Source: "routing"}})
	return false
}

// SelectChannelForRequest resolves the channel for one attempt with the rules
// shared by the HTTP distributor and the Responses WebSocket relay: a pinned
// channel wins, then session affinity (first attempt only), then a random
// eligible channel; every candidate must satisfy the request's channel
// filters. The group the channel was chosen from is returned for auto-group
// callers. The caller still applies SetupContextForSelectedChannel.
func SelectChannelForRequest(c *gin.Context, modelName string, retry *RetryParam) (*model.Channel, string, *ChannelSelectError) {
	constraints := GetChannelConstraints(c)
	if pin, found, overridden := constraints.ResolvedPin(); found {
		for _, lost := range overridden {
			logger.LogWarn(c, common.LogText(
				"channel pin overridden: winning_source=%s winning_channel_id=%d overridden_source=%s overridden_channel_id=%d",
				pin.Source, pin.ChannelId, lost.Source, lost.ChannelId,
			))
		}
		channel, err := model.CacheGetChannel(pin.ChannelId)
		if err != nil {
			return nil, "", pinnedChannelUnavailable(pin, http.StatusBadRequest, i18n.MsgDistributorInvalidChannelId)
		}
		if channel.Status != common.ChannelStatusEnabled {
			return nil, "", pinnedChannelUnavailable(pin, http.StatusForbidden, i18n.MsgDistributorChannelDisabled)
		}
		if ok, kind := model.ChannelSatisfiesFilters(channel, modelName, constraints.Filters); !ok {
			return nil, "", &ChannelSelectError{
				StatusCode: http.StatusBadRequest, Code: types.ErrorCode(kind), MessageID: i18n.MsgDistributorNoAvailableChannel,
				Params:     map[string]any{"Group": common.GetContextKeyString(c, constant.ContextKeyUsingGroup), "Model": modelName},
				FilterKind: kind, Channel: channel,
			}
		}
		return channel, "", nil
	}

	usingGroup := retry.TokenGroup
	var channel *model.Channel
	var selectGroup string
	var exclusiveState *sessionExclusiveState
	if retry.GetRetry() == 0 {
		exclusiveState = prepareSessionExclusiveState(c, usingGroup)
		preferredChannelID, preferredFound := GetPreferredChannelByAffinity(c, modelName, usingGroup)
		if selectErr := finalizeSessionExclusiveSelection(c, exclusiveState, modelName, usingGroup, preferredChannelID, preferredFound, constraints); selectErr != nil {
			return nil, "", selectErr
		}
		if exclusiveState != nil && exclusiveState.Affected && exclusiveState.Bound && exclusiveState.ExclusiveBound {
			boundChannel, boundGroup, boundErr := selectBoundSessionExclusiveChannel(c, exclusiveState, modelName, usingGroup, constraints.Filters)
			if boundErr == nil && boundChannel != nil {
				holdOnStrictChannel(c, boundChannel)
				MarkChannelAffinityUsed(c, boundGroup, boundChannel.Id)
				noteSessionExclusiveSelected(c, boundChannel, boundGroup)
				return boundChannel, boundGroup, nil
			}
			if !leaveSessionExclusiveOwner(c, exclusiveState, modelName, usingGroup, constraints) {
				return nil, "", sessionExclusiveBindingUnavailable()
			}
		}
		if preferredChannelID != 0 || preferredFound {
			affinityUsable := false
			preferred, err := model.CacheGetChannel(preferredChannelID)
			affinitySatisfied := false
			if err == nil && preferred != nil && preferred.Status == common.ChannelStatusEnabled {
				affinitySatisfied, _ = model.ChannelSatisfiesFilters(preferred, modelName, constraints.Filters)
			}
			if affinitySatisfied {
				if usingGroup == "auto" {
					userGroup := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
					for _, g := range GetRequestAutoGroups(c, userGroup) {
						if model.IsChannelEnabledForGroupModel(g, modelName, preferred.Id) {
							if !affinityMayServe(c, g, modelName, preferred, constraints.Filters) {
								break
							}
							selectGroup = g
							common.SetContextKey(c, constant.ContextKeyAutoGroup, g)
							channel = preferred
							affinityUsable = true
							MarkChannelAffinityUsed(c, g, preferred.Id)
							break
						}
					}
				} else if model.IsChannelEnabledForGroupModel(usingGroup, modelName, preferred.Id) &&
					affinityMayServe(c, usingGroup, modelName, preferred, constraints.Filters) {
					channel = preferred
					selectGroup = usingGroup
					affinityUsable = true
					MarkChannelAffinityUsed(c, usingGroup, preferred.Id)
				}
			}
			if !affinityUsable && !ShouldKeepChannelAffinityOnChannelDisabled() {
				ClearCurrentChannelAffinityCache(c)
				ClearLastChannel(c, modelName)
			}
			if !affinityUsable && RequestPolicy(c).SessionMode == "strict" && (exclusiveState == nil || !exclusiveState.Affected) {
				return nil, "", &ChannelSelectError{StatusCode: http.StatusServiceUnavailable, Message: "strict_session_binding_unavailable"}
			}
		}
	}

	if channel == nil {
		var err error
		var configured bool
		channel, selectGroup, err = CacheGetRandomSatisfiedChannel(retry)
		if channel == nil && err == nil {
			groups := []string{usingGroup}
			if usingGroup == "auto" {
				groups = GetRequestAutoGroups(c, common.GetContextKeyString(c, constant.ContextKeyUserGroup))
			}
			configured, err = model.IsModelConfiguredForGroups(groups, modelName)
		}
		if err != nil {
			showGroup := usingGroup
			if usingGroup == "auto" {
				showGroup = fmt.Sprintf("auto(%s)", selectGroup)
			}
			return nil, selectGroup, &ChannelSelectError{
				StatusCode: http.StatusServiceUnavailable, Code: types.ErrorCodeModelNotFound, MessageID: i18n.MsgDistributorGetChannelFailed,
				Params: map[string]any{"Group": showGroup, "Model": modelName, "Error": err.Error()},
			}
		}
		if channel == nil {
			status, messageID := http.StatusNotFound, i18n.MsgDistributorModelNotFound
			if configured {
				status, messageID = http.StatusServiceUnavailable, i18n.MsgDistributorNoAvailableChannel
			}
			return nil, selectGroup, &ChannelSelectError{
				StatusCode: status, Code: types.ErrorCodeModelNotFound, MessageID: messageID,
				Params: map[string]any{"Group": usingGroup, "Model": modelName}, NoAvailableChannel: true,
			}
		}
	}
	if ok, kind := model.ChannelSatisfiesFilters(channel, modelName, constraints.Filters); !ok {
		return nil, selectGroup, &ChannelSelectError{
			StatusCode: http.StatusServiceUnavailable, Code: types.ErrorCodeModelNotFound, MessageID: i18n.MsgDistributorNoAvailableChannel,
			Params:     map[string]any{"Group": common.GetContextKeyString(c, constant.ContextKeyUsingGroup), "Model": modelName},
			FilterKind: kind, Channel: channel, NoAvailableChannel: true,
		}
	}
	noteSessionExclusiveSelected(c, channel, selectGroup)
	return channel, selectGroup, nil
}

func noteSessionExclusiveSelected(c *gin.Context, channel *model.Channel, group string) {
	if channel == nil {
		return
	}
	state := getSessionExclusiveState(c)
	if state == nil || !state.Affected {
		return
	}
	state.SelectedChannelID = channel.Id
	state.SelectedGroup = group
}

// Origin-task pins report a fixed code so task polling can tell a retired
// channel from a malformed request.
func pinnedChannelUnavailable(pin dto.ChannelPin, statusCode int, messageID string) *ChannelSelectError {
	if pin.Source == dto.PinSourceOriginTask {
		return &ChannelSelectError{StatusCode: http.StatusBadRequest, Code: "origin_task_channel_disabled", Message: "origin_task_channel_disabled"}
	}
	return &ChannelSelectError{StatusCode: statusCode, MessageID: messageID}
}

// AppendUsedChannel records an attempted channel in the request's channel
// trail, which the retry log and the consume log's admin_info both read.
func AppendUsedChannel(c *gin.Context, channelID int) {
	c.Set("use_channel", append(c.GetStringSlice("use_channel"), fmt.Sprintf("%d", channelID)))
}

// AddUsedChannelPreference makes the next attempt pick a channel this request
// has not tried yet within its priority tier. The selection falls back to a
// used channel when the tier has no other candidate, so a single-channel tier
// still retries that channel.
func AddUsedChannelPreference(c *gin.Context) {
	if c == nil {
		return
	}
	used := triedChannels(c)
	if len(used) == 0 {
		return
	}
	GetChannelConstraints(c).AddFilter(dto.ChannelFilter{
		Kind:               dto.FilterPreferUnusedChannel,
		ExcludedChannelIDs: used,
	})
}
