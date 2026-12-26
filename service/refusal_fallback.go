package service

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

// A refusal of a fallback category says the asked-for model declines the
// subject, not that the customer violates the usage policy: Anthropic answers
// it from a lower model and bills the fallback attempt separately
// (platform.claude.com/docs/en/build-with-claude/refusals-and-fallback).
// The relay does the same here, because the subscription pool drops the
// server-side `fallbacks` parameter.

// RefusalFallback is the model a request moves to and the channel that serves
// it. The two are chosen together, so a refusal is only withheld from the
// client when an attempt can follow it.
type RefusalFallback struct {
	Model   string
	Channel *model.Channel
	Group   string
}

// replacedRefusal is a refusal the client never saw, because another model was
// asked instead.
type replacedRefusal struct {
	Model     string `json:"model"`
	Category  string `json:"category"`
	ChannelId int    `json:"channel_id"`
}

// refusalFallbackState follows one request through its fallbacks.
type refusalFallbackState struct {
	// setting is read once, so an operator's edit cannot change the chain of a
	// request already walking it.
	setting   operation_setting.RefusalFallbackSetting
	requested string
	refusals  []replacedRefusal
	next      *RefusalFallback
	// refusedAttempts are positions in the request's channel trail. Those
	// channels answered, so a retry has no reason to avoid them.
	refusedAttempts []int
}

func getRefusalFallbackState(c *gin.Context) *refusalFallbackState {
	if c == nil {
		return nil
	}
	state, _ := common.GetContextKeyType[*refusalFallbackState](c, constant.ContextKeyRefusalFallback)
	return state
}

// ArmRefusalFallback lets a refusal of this request be answered by another
// model. Only a caller that handles ErrorCodeUpstreamRefusalFallback arms it;
// everywhere else, such as a channel test, a refusal is delivered.
func ArmRefusalFallback(c *gin.Context, info *relaycommon.RelayInfo) {
	setting := *operation_setting.GetRefusalFallbackSetting()
	if !setting.Enabled || c == nil || info == nil || model_setting.GetGlobalSettings().PassThroughRequestEnabled ||
		len(setting.Chain(info.OriginModelName)) == 0 {
		return
	}
	common.SetContextKey(c, constant.ContextKeyRefusalFallback, &refusalFallbackState{setting: setting, requested: info.OriginModelName})
}

// RefusalFallbackPossible reports whether a refusal of this attempt could be
// answered by another model. A stream holds its opening events back only while
// this is true, so an unrelated model's answer is never delayed.
func RefusalFallbackPossible(c *gin.Context, info *relaycommon.RelayInfo) bool {
	if getRefusalFallbackState(c) == nil || info == nil {
		return false
	}
	// A channel that forwards the received body cannot change its model.
	if info.ChannelMeta != nil && info.ChannelSetting.PassThroughBodyEnabled {
		return false
	}
	// A response that has started cannot be replaced by another model's.
	return info.IsStream || !c.Writer.Written()
}

// PlanRefusalFallback finds the model and channel that answer a refusal of this
// attempt and keeps them for TakeRefusalFallback. It reports false when the
// refusal stands: the category has no fallback, the chain is spent, or no
// channel of the request serves a model further down.
func PlanRefusalFallback(c *gin.Context, info *relaycommon.RelayInfo, category string) bool {
	if !RefusalFallbackPossible(c, info) {
		return false
	}
	state := getRefusalFallbackState(c)
	for servedBy := info.OriginModelName; ; {
		next := state.setting.NextModel(state.requested, servedBy, category)
		if next == "" {
			return false
		}
		if state.next = findFallbackChannel(c, info, next, info.ChannelId); state.next != nil {
			break
		}
		// A model the request cannot reach is skipped rather than ending the
		// chain: the one below it may be served.
		servedBy = next
	}
	state.refusals = append(state.refusals, replacedRefusal{Model: info.OriginModelName, Category: category, ChannelId: info.ChannelId})
	if attempts := len(c.GetStringSlice("use_channel")); attempts > 0 {
		state.refusedAttempts = append(state.refusedAttempts, attempts-1)
	}
	logger.LogInfo(c, common.LogText("refusal fallback: %s refused this request (category %q); asking %s on channel #%d", info.OriginModelName, category, state.next.Model, state.next.Channel.Id))
	return true
}

// TakeRefusalFallback returns the fallback the refused attempt planned, once.
func TakeRefusalFallback(c *gin.Context) *RefusalFallback {
	state := getRefusalFallbackState(c)
	if state == nil {
		return nil
	}
	next := state.next
	state.next = nil
	return next
}

// StickyRefusalFallback is the fallback that already answered this
// conversation, or nil. It is Anthropic's sticky routing: without it every turn
// of a refused session spends one refused attempt on a pool account first.
func StickyRefusalFallback(c *gin.Context, info *relaycommon.RelayInfo) *RefusalFallback {
	state := getRefusalFallbackState(c)
	if state == nil || state.setting.StickySeconds <= 0 || info.Request == nil {
		return nil
	}
	pinned, ok := findStickyFallback(info.UserId, violationConversationKeys(humanMessages(info.Request)), common.GetTimestamp())
	// Only a model of this request's own chain is used, so a conversation that
	// moves to another model keeps the routing of that model.
	if !ok || !slices.ContainsFunc(state.setting.Chain(state.requested), func(name string) bool { return strings.EqualFold(name, pinned.model) }) {
		return nil
	}
	// The distributor's channel comes first: it carries the session's affinity
	// and holds its prompt cache.
	fallback := findFallbackChannel(c, info, pinned.model, common.GetContextKeyInt(c, constant.ContextKeyChannelId), pinned.channelId)
	if fallback != nil {
		logger.LogInfo(c, common.LogText("refusal fallback: this conversation was answered by %s, asking it instead of %s", fallback.Model, state.requested))
	}
	return fallback
}

// ApplyRefusalFallback points the request at a fallback's model. The caller
// then sets the fallback's channel up, as for any selected channel.
func ApplyRefusalFallback(c *gin.Context, info *relaycommon.RelayInfo, fallback *RefusalFallback) {
	info.OriginModelName = fallback.Model
	common.SetContextKey(c, constant.ContextKeyOriginalModel, fallback.Model)
	info.DiscardAttemptOutput()
	// A later retry must not land on a channel that forwards the old model.
	filter := modelRewriteFilter(c)
	if constraints := GetChannelConstraints(c); !slices.ContainsFunc(constraints.Filters, func(f dto.ChannelFilter) bool { return f.Kind == filter.Kind }) {
		constraints.AddFilter(filter)
	}
	if info.TokenGroup == "auto" {
		groups := GetRequestAutoGroups(c, common.GetContextKeyString(c, constant.ContextKeyUserGroup))
		common.SetContextKey(c, constant.ContextKeyAutoGroup, fallback.Group)
		common.SetContextKey(c, constant.ContextKeyAutoGroupIndex, max(slices.Index(groups, fallback.Group), 0))
	}
}

func modelRewriteFilter(c *gin.Context) dto.ChannelFilter {
	filter := dto.ChannelFilter{Kind: dto.FilterModelRewrite}
	if c.Request != nil && c.Request.URL != nil {
		filter.RequestPath = c.Request.URL.Path
	}
	return filter
}

// findFallbackChannel finds a channel that answers modelName for this request:
// a preferred one if it can, in order, else the one ordinary selection picks
// from the highest priority. The refused channel is preferred because priority
// is price order, and it answered: only the model declined.
func findFallbackChannel(c *gin.Context, info *relaycommon.RelayInfo, modelName string, preferred ...int) *RefusalFallback {
	if !tokenAllowsModel(c, modelName) {
		return nil
	}
	constraints := GetChannelConstraints(c)
	filters := append(slices.Clone(constraints.Filters), modelRewriteFilter(c))
	groups := requestGroups(c, info)

	pin, pinned, _ := constraints.ResolvedPin()
	if pinned {
		preferred = []int{pin.ChannelId}
	}
	for _, id := range preferred {
		if id <= 0 {
			continue
		}
		channel, err := model.CacheGetChannel(id)
		if err != nil || channel == nil || channel.Status != common.ChannelStatusEnabled {
			continue
		}
		if ok, _ := model.ChannelSatisfiesFilters(channel, modelName, filters); !ok {
			continue
		}
		for _, group := range groups {
			if model.IsChannelEnabledForGroupModel(group, modelName, id) {
				return &RefusalFallback{Model: modelName, Channel: channel, Group: group}
			}
		}
	}
	// A pinned request, a strict session and a request its strict channel holds
	// stay on their channel or refuse.
	if pinned || RequestPolicy(c).SessionMode == "strict" || HeldByStrictChannel(c) {
		return nil
	}
	for _, group := range groups {
		channel, err := pickChannel(c, group, modelName, 0, filters, untriedChannelFilters(c, filters))
		if err != nil {
			logger.LogError(c, common.LogText("refusal fallback: cannot select a channel for %s: %s", modelName, err.Error()))
			continue
		}
		if channel != nil {
			return &RefusalFallback{Model: modelName, Channel: channel, Group: group}
		}
	}
	return nil
}

// requestGroups is the groups whose channels may serve this request, in order.
func requestGroups(c *gin.Context, info *relaycommon.RelayInfo) []string {
	switch info.TokenGroup {
	case "":
		return []string{info.UsingGroup}
	case "auto":
		groups := GetRequestAutoGroups(c, common.GetContextKeyString(c, constant.ContextKeyUserGroup))
		// The group the request is priced at comes first.
		if current := common.GetContextKeyString(c, constant.ContextKeyAutoGroup); slices.Contains(groups, current) {
			groups = append([]string{current}, slices.DeleteFunc(slices.Clone(groups), func(group string) bool { return group == current })...)
		}
		return groups
	}
	return []string{info.TokenGroup}
}

// clientMayAsk reports whether the client could send this request for modelName
// itself: its key allows the model and a channel of its groups serves it.
func clientMayAsk(c *gin.Context, info *relaycommon.RelayInfo, modelName string) bool {
	return tokenAllowsModel(c, modelName) && slices.ContainsFunc(requestGroups(c, info), func(group string) bool {
		channel, err := model.GetRandomSatisfiedChannel(group, modelName, 0, GetChannelConstraints(c).Filters)
		return err == nil && channel != nil
	})
}

// tokenAllowsModel applies the API key's model limit to a model the customer
// did not name, as the distributor applies it to the one they did.
func tokenAllowsModel(c *gin.Context, modelName string) bool {
	if !common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled) {
		return true
	}
	limit, _ := common.GetContextKeyType[map[string]bool](c, constant.ContextKeyTokenModelLimit)
	return TokenModelLimitAllows(limit, modelName)
}

// TokenModelLimitAllows reports whether a token model-limit map authorizes
// model. Exact name, wildcard-normalized name, and routing-normalized name
// (modifiers and legacy aliases stripped) are all accepted.
func TokenModelLimitAllows(limit map[string]bool, model string) bool {
	if limit[model] {
		return true
	}
	if formatted := ratio_setting.FormatMatchingModelName(model); limit[formatted] {
		return true
	}
	return limit[ratio_setting.RoutingMatchModelName(model)]
}

// triedChannels are the channels this request has failed on, from its channel
// trail. An attempt whose refusal another model replaces is not a failure.
func triedChannels(c *gin.Context) []int {
	var refused []int
	if state := getRefusalFallbackState(c); state != nil {
		refused = state.refusedAttempts
	}
	var tried []int
	for position, raw := range c.GetStringSlice("use_channel") {
		if id, err := strconv.Atoi(raw); err == nil && id > 0 && !slices.Contains(refused, position) {
			tried = append(tried, id)
		}
	}
	return tried
}

// RefusalFallbackModels returns the model the customer asked for and the one
// the request moved to, or two empty strings when it did not move.
func RefusalFallbackModels(c *gin.Context, info *relaycommon.RelayInfo) (requested, served string) {
	state := getRefusalFallbackState(c)
	if state == nil || info == nil || state.requested == info.OriginModelName {
		return "", ""
	}
	return state.requested, info.OriginModelName
}

// answeredRefusal is the refusal of the asked-for model that another model
// answered in this request, or nil.
func answeredRefusal(c *gin.Context) *replacedRefusal {
	state := getRefusalFallbackState(c)
	if state == nil || len(state.refusals) == 0 || common.GetContextKeyBool(c, constant.ContextKeyUpstreamRefusal) {
		return nil
	}
	return &state.refusals[0]
}

// appendRefusalFallbackForLog tells the log owner which model they asked for
// when another one served the request, and returns the sentence that says so.
// Which channel refused stays admin-only.
func appendRefusalFallbackForLog(c *gin.Context, info *relaycommon.RelayInfo, other *model.LogOther) *common.Message {
	requested, served := RefusalFallbackModels(c, info)
	if requested == "" || other == nil {
		return nil
	}
	state := getRefusalFallbackState(c)
	other.SetPublic("fallback_from", requested)
	if len(state.refusals) > 0 {
		other.SetAdmin("replaced_refusals", state.refusals)
	}
	// The refusal the customer received is explained by its own fields.
	if common.GetContextKeyBool(c, constant.ContextKeyUpstreamRefusal) {
		return nil
	}
	params := map[string]any{"requested": requested, "model": served}
	if len(state.refusals) == 0 {
		return common.NewMessage("Answered by {{model}}, which took over this conversation after {{requested}} declined it under its usage policy", params)
	}
	return common.NewMessage("Answered by {{model}}, because {{requested}} declined this request under its usage policy", params)
}

// lowerPriceMessage says that the request was charged at the price of the model
// the customer asked for, or returns nil when the answering model's applied.
func lowerPriceMessage(c *gin.Context, info *relaycommon.RelayInfo) *common.Message {
	requested, served := RefusalFallbackModels(c, info)
	if requested == "" || info.RequestedPricing == nil || info.BillingModelName != info.RequestedPricing.BillingModelName {
		return nil
	}
	return common.NewMessage("Charged at the price of {{requested}}, which is lower than that of {{model}}", map[string]any{"requested": requested, "model": served})
}

// stickyFallback is the model and channel that answered a refused conversation
// and how long later turns of it keep going there.
type stickyFallback struct {
	model     string
	channelId int
	until     int64
}

// stickyFallbacks keeps each user's conversations that a fallback model
// answered. It lives in process memory, like the violation guard's state: one
// new-api instance serves the relay, and a lost entry only costs the next turn
// one refused attempt.
var stickyFallbacks = struct {
	sync.RWMutex
	byUser map[int]map[string]stickyFallback
}{byUser: map[int]map[string]stickyFallback{}}

// RememberRefusalFallback keeps the conversation of a request whose refusal a
// fallback model answered, so its later turns start there.
func RememberRefusalFallback(c *gin.Context, info *relaycommon.RelayInfo) {
	state := getRefusalFallbackState(c)
	if state == nil || state.setting.StickySeconds <= 0 || answeredRefusal(c) == nil || info.Request == nil {
		return
	}
	keys := violationConversationKeys(humanMessages(info.Request))
	if len(keys) == 0 {
		return
	}
	now := common.GetTimestamp()
	// The last key is the whole conversation up to the answered turn; a later
	// turn carries it as one of its own keys.
	rememberStickyFallback(info.UserId, keys[len(keys)-1], stickyFallback{
		model: info.OriginModelName, channelId: info.ChannelId, until: now + int64(state.setting.StickySeconds),
	}, now)
}

func rememberStickyFallback(userId int, key string, sticky stickyFallback, now int64) {
	stickyFallbacks.Lock()
	defer stickyFallbacks.Unlock()
	if stickyFallbacks.byUser[userId] == nil {
		stickyFallbacks.byUser[userId] = map[string]stickyFallback{}
	}
	// Each write drops this user's expired conversations, so a long-lived
	// process does not keep every conversation it ever served.
	for key, sticky := range stickyFallbacks.byUser[userId] {
		if sticky.until <= now {
			delete(stickyFallbacks.byUser[userId], key)
		}
	}
	stickyFallbacks.byUser[userId][key] = sticky
}

// findStickyFallback finds the entry of the latest turn a fallback answered.
// keys run from the first human message on, so the search starts at the end.
func findStickyFallback(userId int, keys []string, now int64) (stickyFallback, bool) {
	stickyFallbacks.RLock()
	defer stickyFallbacks.RUnlock()
	for _, key := range slices.Backward(keys) {
		if sticky, ok := stickyFallbacks.byUser[userId][key]; ok && sticky.until > now {
			return sticky, true
		}
	}
	return stickyFallback{}, false
}

// ForgetFallbacks drops a user's sticky conversations. An operator who lifts a
// customer's violations also releases the models their sessions were pinned to.
func ForgetFallbacks(userId int) {
	stickyFallbacks.Lock()
	defer stickyFallbacks.Unlock()
	delete(stickyFallbacks.byUser, userId)
}
