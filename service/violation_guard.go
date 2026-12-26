package service

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
)

// maxViolationExcerptBytes caps the refused message kept for review.
const maxViolationExcerptBytes = 4096

// refusedMessagePreviewRunes caps how much of the refused message a blocked
// request quotes back to the customer.
const refusedMessagePreviewRunes = 40

// refusedMessagePreview is the start of a refused message on one line, for
// the customer to find the message in the conversation.
func refusedMessagePreview(message string) string {
	runes := []rune(strings.Join(strings.Fields(message), " "))
	if len(runes) <= refusedMessagePreviewRunes {
		return string(runes)
	}
	return string(runes[:refusedMessagePreviewRunes]) + "…"
}

// minViolationMergeSeconds groups refusals into one strike when suspension is
// off, so the parallel requests of one incident still count once.
const minViolationMergeSeconds = 10 * 60

// lenientBlockSeconds is how soon after a lenient refusal of a conversation
// a further refusal of it blocks the conversation. A customer who rewords the
// refused ask at once is refused again within it. Anthropic's classifier
// over-refuses the lenient categories, and a misfire later in a long session
// only holds the conversation again (production, 2026-12-13: user 13's video
// work in Claude Code was refused 15 to 36 minutes apart, and each second
// refusal blocked the whole session).
const lenientBlockSeconds = 10 * 60

// warningMergeSeconds is how long after a warning other refusals still merge
// into it. It covers the parallel requests of one incident, which arrive
// within seconds, but not a customer who keeps opening new conversations the
// upstream refuses.
const warningMergeSeconds = 2 * 60

// violationGuardReloadSeconds is how long the loaded state serves the relay
// before it is read again from the database. During a blue/green release the
// other color records strikes and lifts in the database only; this bounds how
// long this one misses them.
const violationGuardReloadSeconds = 10 * 60

// violationGuardState is what the relay checks on every request: suspended
// users, the refused conversations of each user, when each user's client
// checks were refused within ClientCheckWindowSeconds, and when each user's
// requests to the uncounted models were refused within
// ModelRefusalWindowSeconds, oldest first. It lives in process memory because
// one new-api instance serves the relay. It loads from the database on first
// use and again every violationGuardReloadSeconds, and every strike or lift
// writes the database first and then this copy, counting a generation.
var violationGuardState = struct {
	sync.RWMutex
	loaded         bool
	loadedAt       int64
	generation     uint64
	suspendedUntil map[int]int64
	conversations  map[int]map[string]model.RefusedConversation
	clientChecks   map[int][]int64
	modelRefusals  map[int][]int64
}{}

// violationGuardSnapshot is the guard state as read from the database.
type violationGuardSnapshot struct {
	suspendedUntil map[int]int64
	conversations  map[int]map[string]model.RefusedConversation
	clientChecks   map[int][]int64
	modelRefusals  map[int][]int64
}

func loadViolationGuardState(setting *operation_setting.ViolationGuardSetting, now, windowStart int64) bool {
	violationGuardState.RLock()
	loaded := violationGuardState.loaded
	fresh := loaded && now-violationGuardState.loadedAt < violationGuardReloadSeconds
	generation := violationGuardState.generation
	violationGuardState.RUnlock()
	if fresh {
		return true
	}
	var snapshot violationGuardSnapshot
	var err error
	snapshot.suspendedUntil, err = model.GetActiveViolationSuspensions(now)
	if err == nil {
		snapshot.conversations, err = model.GetRefusedViolationConversations(windowStart, setting.LenientCategory)
	}
	if err == nil {
		snapshot.clientChecks, err = model.GetRecentUncountedRefusals(model.ViolationActionClientCheck, now-operation_setting.ClientCheckWindowSeconds)
	}
	if err == nil {
		snapshot.modelRefusals, err = model.GetRecentUncountedRefusals(model.ViolationActionModelRefusal, now-operation_setting.ModelRefusalWindowSeconds)
	}
	if err != nil {
		common.SysError(common.LogText("violation guard: failed to load suspensions, refused conversations and uncounted refusals: %s", err.Error()))
		// A failed reload keeps serving what was loaded before.
		return loaded
	}
	installViolationGuardState(snapshot, generation, now)
	return true
}

// installViolationGuardState replaces the loaded state with a snapshot read
// at generation. It keeps the loaded state instead when a strike or a lift
// changed it after that, since the read may predate the change; the state
// stays due for a reload, so the next request reads again. It reports whether
// the snapshot was installed.
func installViolationGuardState(snapshot violationGuardSnapshot, generation uint64, now int64) bool {
	violationGuardState.Lock()
	defer violationGuardState.Unlock()
	if violationGuardState.loaded && violationGuardState.generation != generation {
		return false
	}
	violationGuardState.suspendedUntil = snapshot.suspendedUntil
	violationGuardState.conversations = snapshot.conversations
	violationGuardState.clientChecks = snapshot.clientChecks
	violationGuardState.modelRefusals = snapshot.modelRefusals
	violationGuardState.loaded = true
	violationGuardState.loadedAt = now
	return true
}

// Violation guard verdicts on a request.
const (
	violationVerdictSuspended    = "suspended"
	violationVerdictConversation = "conversation"
	violationVerdictClientCheck  = "client_check"
	violationVerdictModelRefusal = "model_refusal"
	violationVerdictResend       = "resend"
	// violationVerdictSwitch lets the request pass: it asks a held
	// conversation again of a model that may answer in place of the one that
	// refused it.
	violationVerdictSwitch = "switch"
)

// violationRefusedRecently reports whether the upstream refused one of the
// user's conversations within the strike window. It reads the guard's loaded
// state, so it is false while the guard is off.
func violationRefusedRecently(userId int) bool {
	setting := operation_setting.GetViolationGuardSetting()
	windowStart := common.GetTimestamp() - int64(setting.StrikeWindowDays)*86400
	violationGuardState.RLock()
	defer violationGuardState.RUnlock()
	for _, conversation := range violationGuardState.conversations[userId] {
		if conversation.RefusedAt > windowStart {
			return true
		}
	}
	return false
}

// CheckViolationGuard rejects, before any channel is used, a request from an
// account suspended for a violation, a client check from an account whose
// client checks the upstream keeps refusing, a request to an uncounted model
// from an account whose requests to those models it keeps refusing, a request that resends a
// conversation the upstream refused, or a request that repeats a held
// conversation's refused request with no new human message, unless it asks a
// model that may answer in place of the one that refused. In observe mode it
// only logs what it would reject. When the state cannot be loaded the request
// passes.
func CheckViolationGuard(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	_, apiErr := violationGuardVerdict(c, info)
	return apiErr
}

// violationGuardVerdict is CheckViolationGuard that also reports what it
// found, violationVerdictSuspended, violationVerdictClientCheck,
// violationVerdictModelRefusal, violationVerdictConversation, violationVerdictResend
// or violationVerdictSwitch, in either mode.
// A rejection is a 400: Claude Code reads a 403 as a rejected API key and
// shows "Credentials rejected" instead of the message.
func violationGuardVerdict(c *gin.Context, info *relaycommon.RelayInfo) (string, *types.NewAPIError) {
	setting := operation_setting.GetViolationGuardSetting()
	if !setting.Enabled || info == nil {
		return "", nil
	}
	now := common.GetTimestamp()
	windowStart := now - int64(setting.StrikeWindowDays)*86400
	if !loadViolationGuardState(setting, now, windowStart) {
		return "", nil
	}
	enforce := setting.Mode == operation_setting.ViolationGuardModeEnforce

	violationGuardState.RLock()
	suspendedUntil := violationGuardState.suspendedUntil[info.UserId]
	hasRefusedConversations := len(violationGuardState.conversations[info.UserId]) > 0
	violationGuardState.RUnlock()

	if suspendedUntil > now {
		if enforce {
			until := time.Unix(suspendedUntil, 0).UTC().Format("2006-01-02 15:04 UTC")
			return violationVerdictSuspended, types.NewErrorWithStatusCode(errors.New(i18n.T(c, i18n.MsgViolationSuspended, map[string]any{"Until": until})),
				types.ErrorCodeViolationSuspended, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
		logger.LogInfo(c, common.LogText("violation guard (observe): user %d is suspended; enforce mode would reject this request", info.UserId))
		return violationVerdictSuspended, nil
	}
	if limit := setting.ModelRefusalLimit; limit > 0 && setting.UncountedModel(info.OriginModelName) {
		if refused := recentUncountedRefusals(model.ViolationActionModelRefusal, info.UserId, now-operation_setting.ModelRefusalWindowSeconds); refused >= limit {
			if !enforce {
				logger.LogInfo(c, common.LogText("violation guard (observe): user %d asked for %s after %d of its requests were refused; enforce mode would reject this request", info.UserId, info.OriginModelName, refused))
				return violationVerdictModelRefusal, nil
			}
			RequestPolicy(c).AddEvent(PolicyEvent{ErrorCode: string(types.ErrorCodeViolationModelRefusalBlocked), ErrorSource: "local", Decision: PolicyDecision{Action: "stop", Reason: "local_rejection", Source: "global"}, Health: "unchanged"})
			return violationVerdictModelRefusal, types.NewErrorWithStatusCode(errors.New(i18n.T(c, i18n.MsgViolationModelRefusalBlocked, map[string]any{"Count": refused, "Model": info.OriginModelName})),
				types.ErrorCodeViolationModelRefusalBlocked, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
	}
	if limit := setting.ClientCheckLimit; limit > 0 && clientCheckRequest(info.Request) {
		if refused := recentUncountedRefusals(model.ViolationActionClientCheck, info.UserId, now-operation_setting.ClientCheckWindowSeconds); refused >= limit {
			if !enforce {
				logger.LogInfo(c, common.LogText("violation guard (observe): user %d sent a client check after %d were refused; enforce mode would reject this request", info.UserId, refused))
				return violationVerdictClientCheck, nil
			}
			RequestPolicy(c).AddEvent(PolicyEvent{ErrorCode: string(types.ErrorCodeViolationClientCheckBlocked), ErrorSource: "local", Decision: PolicyDecision{Action: "stop", Reason: "local_rejection", Source: "global"}, Health: "unchanged"})
			return violationVerdictClientCheck, types.NewErrorWithStatusCode(errors.New(i18n.T(c, i18n.MsgViolationClientCheckBlocked, map[string]any{"Count": refused})),
				types.ErrorCodeViolationClientCheckBlocked, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
		}
	}
	if !hasRefusedConversations {
		return "", nil
	}

	keys := violationConversationKeys(humanMessages(info.Request))
	var blocked, resent *model.RefusedConversation
	violationGuardState.RLock()
	for i, key := range keys {
		conversation, ok := violationGuardState.conversations[info.UserId][key]
		if !ok || conversation.RefusedAt <= windowStart {
			continue
		}
		if conversation.Blocked {
			blocked = &conversation
			break
		}
		// A held conversation resent with no new human message is the
		// refused request again, as a client's automatic retry sends it.
		if i == len(keys)-1 {
			resent = &conversation
		}
	}
	violationGuardState.RUnlock()
	if blocked == nil && resent != nil {
		fallback := operation_setting.GetRefusalFallbackSetting()
		if fallback.MayAnswer(resent.ModelName, resent.Category, info.OriginModelName) {
			return violationVerdictSwitch, nil
		}
		if !enforce {
			logger.LogInfo(c, common.LogText("violation guard (observe): user %d resent a refused request unchanged; enforce mode would reject this request", info.UserId))
			return violationVerdictResend, nil
		}
		// Claude Code asks the refusing model once more before it switches to
		// another, and only a refusal makes it switch.
		if strings.EqualFold(resent.ModelName, info.OriginModelName) && riskOfficialUA.MatchString(c.Request.UserAgent()) {
			next := fallback.NextModel(info.OriginModelName, info.OriginModelName, resent.Category)
			// A model this relay does not serve is skipped, because the one
			// below it may be served.
			for next != "" && !clientMayAsk(c, info, next) {
				next = fallback.NextModel(info.OriginModelName, next, resent.Category)
			}
			if next != "" {
				common.SetContextKey(c, constant.ContextKeyRepeatedRefusal, resent.Category)
			}
		}
		RequestPolicy(c).AddEvent(PolicyEvent{ErrorCode: string(types.ErrorCodeViolationConversationBlocked), ErrorSource: "local", Decision: PolicyDecision{Action: "stop", Reason: "local_rejection", Source: "global"}, Health: "unchanged"})
		return violationVerdictResend, types.NewErrorWithStatusCode(errors.New(i18n.T(c, i18n.MsgViolationResendBlocked)),
			types.ErrorCodeViolationConversationBlocked, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	}
	if blocked == nil {
		return "", nil
	}
	if !enforce {
		logger.LogInfo(c, common.LogText("violation guard (observe): user %d resent a refused conversation; enforce mode would reject this request", info.UserId))
		return violationVerdictConversation, nil
	}
	RequestPolicy(c).AddEvent(PolicyEvent{ErrorCode: string(types.ErrorCodeViolationConversationBlocked), ErrorSource: "local", Decision: PolicyDecision{Action: "stop", Reason: "local_rejection", Source: "global"}, Health: "unchanged"})
	message := i18n.T(c, i18n.MsgViolationConversationBlocked)
	if preview := refusedMessagePreview(blocked.Message); preview != "" {
		message = i18n.T(c, i18n.MsgViolationConversationBlockedQuoted, map[string]any{"Message": preview})
	}
	return violationVerdictConversation, types.NewErrorWithStatusCode(errors.New(message),
		types.ErrorCodeViolationConversationBlocked, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
}

// RecordUpstreamRefusal turns an upstream usage-policy refusal of this request
// into a violation record and applies the strike policy. The response has
// already been sent; the database work runs off the request.
func RecordUpstreamRefusal(c *gin.Context, info *relaycommon.RelayInfo) {
	setting := *operation_setting.GetViolationGuardSetting()
	if !setting.Enabled || info == nil {
		return
	}
	record := model.ViolationRecord{
		UserId:    info.UserId,
		TokenId:   info.TokenId,
		ChannelId: info.ChannelId,
		ModelName: info.OriginModelName,
		RequestId: info.RequestId,
		Category:  common.GetContextKeyString(c, constant.ContextKeyUpstreamRefusalCategory),
	}
	if !common.GetContextKeyBool(c, constant.ContextKeyUpstreamRefusal) {
		// A refusal another model answered is recorded for the operators to
		// read and counted against no one. One the customer received is judged
		// like any other, whichever model of the chain gave it.
		answered := answeredRefusal(c)
		if answered == nil {
			return
		}
		record.AnsweredByFallback = true
		record.ModelName, record.Category, record.ChannelId = answered.Model, answered.Category, answered.ChannelId
	}
	record.Category = record.Category[:min(len(record.Category), 64)]
	if messages := humanMessages(info.Request); len(messages) > 0 {
		excerpt := strings.TrimSuffix(messages[len(messages)-1], "\n")
		record.Excerpt = strings.ToValidUTF8(excerpt[:min(len(excerpt), maxViolationExcerptBytes)], "")
		// A conversation another model answered is neither held nor blocked:
		// its later turns go to that model, so it gets no conversation key.
		if !record.AnsweredByFallback {
			record.ConversationKey, record.HeldConversationKey = refusedConversationKeys(setting, info.UserId, messages, record.Category)
		}
	}
	gopool.Go(func() {
		if err := applyViolationStrike(setting, record, common.GetTimestamp()); err != nil {
			common.SysError(common.LogText("violation guard: failed to record a refusal for user %d: %s", record.UserId, err.Error()))
			return
		}
		if user, err := model.GetUserCache(record.UserId); err == nil && !violationExempt(user.Role) &&
			!record.AnsweredByFallback && !clientCheckRefusal(setting, record) && !modelRefusal(setting, record) {
			rememberRefusedMessage(record.Excerpt)
		}
	})
}

// refusedConversationKeys is the conversation a refusal is recorded under, and
// the earlier conversation it continues.
func refusedConversationKeys(setting operation_setting.ViolationGuardSetting, userId int, messages []string, category string) (string, string) {
	keys := violationConversationKeys(messages)
	conversationKey, heldKey := keys[len(keys)-1], ""
	// A lenient refusal of a conversation the upstream already refused merges
	// into the earlier refusal. Within lenientBlockSeconds of that refusal it
	// is recorded under the earlier conversation, which blocks the
	// conversation. Later it is recorded under its own key, which only holds
	// the conversation again: the refused request is not resent, and the
	// customer can continue.
	if setting.LenientCategory(category) {
		now := common.GetTimestamp()
		windowStart := now - int64(setting.StrikeWindowDays)*86400
		violationGuardState.RLock()
		defer violationGuardState.RUnlock()
		for _, key := range keys {
			conversation, ok := violationGuardState.conversations[userId][key]
			if !ok || conversation.RefusedAt <= windowStart {
				continue
			}
			if conversation.RefusedAt > now-lenientBlockSeconds {
				return key, ""
			}
			if heldKey == "" {
				heldKey = key
			}
		}
	}
	return conversationKey, heldKey
}

// clientCheckRefusal reports whether a refusal judged a request the client
// sent on its own rather than the customer's ask; see clientCheckMessage. The
// upstream refuses many of them as reasoning_extraction. Only lenient
// categories qualify, so a client that copies the wrapper cannot hide a
// refusal of another category.
func clientCheckRefusal(setting operation_setting.ViolationGuardSetting, record model.ViolationRecord) bool {
	return setting.LenientCategory(record.Category) && clientCheckMessage(record.Excerpt)
}

// modelRefusal reports whether a refusal came from a model whose upstream
// classifier refuses clients' own context: the excerpt, the customer's latest
// message, is then rarely what was refused. Only lenient categories qualify,
// so a refusal of another category on these models still counts.
func modelRefusal(setting operation_setting.ViolationGuardSetting, record model.ViolationRecord) bool {
	return setting.LenientCategory(record.Category) && setting.UncountedModel(record.ModelName)
}

// clientCheckPrefixes start the latest human message of a client check, a
// side request Claude Code writes from the session rather than from what the
// customer typed. Auto mode's check before a tool call wraps the session in
// <transcript>, and newer clients put a <tools-used-before-summary> block
// first (production refusals since 2026-11-26). The tool-use summary request
// starts with the same block, followed by the tools' inputs and outputs.
var clientCheckPrefixes = []string{"<transcript>", "<tools-used-before-summary>"}

// clientCheckMessage reports whether a human message is a client check's.
func clientCheckMessage(message string) bool {
	for _, prefix := range clientCheckPrefixes {
		if strings.HasPrefix(message, prefix) {
			return true
		}
	}
	return false
}

// clientCheckRequest reports whether a request has the shape of a client
// check: its latest human message, the one a refusal records as the excerpt,
// is a client check's. A request carries no refusal category yet, so the
// shape alone decides; it is only stopped for a customer whose checks were
// already refused.
func clientCheckRequest(request dto.Request) bool {
	messages := humanMessages(request)
	return len(messages) > 0 && clientCheckMessage(messages[len(messages)-1])
}

// recentUncountedRefusals counts the user's refusals recorded with the
// action, client_check or model_refusal, after since.
func recentUncountedRefusals(action string, userId int, since int64) int {
	violationGuardState.RLock()
	defer violationGuardState.RUnlock()
	times := violationGuardState.clientChecks[userId]
	if action == model.ViolationActionModelRefusal {
		times = violationGuardState.modelRefusals[userId]
	}
	refused := 0
	for _, refusedAt := range times {
		if refusedAt > since {
			refused++
		}
	}
	return refused
}

// violationExempt reports whether a user with this role is outside risk
// control: administrators and root are neither checked nor recorded, and their
// refusals do not feed the risk gate's similarity check.
func violationExempt(role int) bool {
	return role >= common.RoleAdminUser
}

// applyViolationStrike records one refusal. A refusal starts a new strike
// unless its conversation already has a counted strike in the window, or the
// user's last strike is recent enough to merge with: the suspension period,
// at least minViolationMergeSeconds. Strikes count only within the mode they
// were recorded in, so observe mode is a dry run and enforce mode starts from
// zero. A new strike of a lenient category is a warning instead, which
// restricts nothing and does not count, while the user's incidents of that
// category within LenientWarningWindowSeconds are fewer than LenientWarnings.
// Each category has its own warnings. A lenient refusal only holds its
// conversation, so the customer can continue it; a further refusal of a held
// conversation merges into the first, and blocks the conversation when it
// comes within lenientBlockSeconds of the last one. A refusal of any other
// category blocks its conversation at once. A strike suspends once the user's
// strikes in the window reach SuspendStrikes; an earlier one only blocks or
// holds its conversation. Reaching BanStrikes by a lenient category suspends
// instead of disabling the account, and the operators are told to decide.
// Administrators are not recorded.
func applyViolationStrike(setting operation_setting.ViolationGuardSetting, record model.ViolationRecord, now int64) error {
	user, err := model.GetUserCache(record.UserId)
	if err != nil {
		return err
	}
	if violationExempt(user.Role) {
		return nil
	}
	state, err := model.GetUserViolationState(record.UserId)
	if err != nil {
		return err
	}
	windowStart := max(now-int64(setting.StrikeWindowDays)*86400, state.ForgivenAt)
	record.CreatedAt = now
	record.Mode = setting.Mode

	mergeSeconds := max(int64(setting.SuspendHours)*3600, minViolationMergeSeconds)
	banReview := false
	// A refused client check, or a lenient refusal by an uncounted model, is
	// recorded and its conversation held, but it neither starts nor joins an
	// incident.
	if record.AnsweredByFallback {
		// Another model answered the request. Anthropic routes these
		// categories to a lower model instead of refusing, so the customer
		// did nothing the guard should act on.
		record.Action = model.ViolationActionFallback
	} else if clientCheckRefusal(setting, record) {
		record.Action = model.ViolationActionClientCheck
	} else if modelRefusal(setting, record) {
		record.Action = model.ViolationActionModelRefusal
	} else {
		lenient := setting.LenientCategory(record.Category)
		repeated := false
		if lenient && record.ConversationKey != "" {
			conversationKey := record.ConversationKey
			if record.HeldConversationKey != "" {
				conversationKey = record.HeldConversationKey
			}
			if repeated, err = model.HasViolationInConversation(record.UserId, conversationKey, windowStart); err != nil {
				return err
			}
		}
		newStrike := !repeated
		if newStrike && record.ConversationKey != "" {
			counted, err := model.HasViolationStrikeInConversation(record.UserId, record.Mode, record.ConversationKey, windowStart)
			if err != nil {
				return err
			}
			newStrike = !counted
		}
		if newStrike {
			if newStrike, err = model.ClaimViolationStrike(record.UserId, record.Mode, now, now-mergeSeconds); err != nil {
				return err
			}
		}
		record.Action = model.ViolationActionMerged
		if newStrike {
			warn := false
			if lenient {
				since := max(now-operation_setting.LenientWarningWindowSeconds, windowStart)
				incidents, err := model.CountViolationIncidents(record.UserId, record.Mode, record.Category, since)
				if err != nil {
					return err
				}
				warn = incidents < int64(setting.LenientWarnings)
				// Operators who keep lifting a customer have judged that the
				// classifier misreads their work. A lenient refusal of theirs
				// stays a warning instead of escalating; a category that is
				// not lenient still counts, so a real violation is unaffected.
				if !warn && setting.TrustAfterLifts > 0 && state.ForgivenCount >= setting.TrustAfterLifts {
					common.SysLog(common.LogText("violation guard: user %d has been lifted %d times; keeping this %s refusal a warning", record.UserId, state.ForgivenCount, record.Category))
					warn = true
				}
			}
			strikes, err := model.CountViolationStrikes(record.UserId, record.Mode, windowStart)
			if err != nil {
				return err
			}
			banDue := setting.BanStrikes > 0 && strikes+1 >= int64(setting.BanStrikes)
			suspendDue := strikes+1 >= int64(setting.SuspendStrikeLimit())
			switch {
			case warn:
				record.Action = model.ViolationActionWarn
			case banDue && !lenient:
				record.Action = model.ViolationActionBan
			case setting.SuspendHours > 0 && (suspendDue || banDue):
				record.Action = model.ViolationActionSuspend
			default:
				record.Action = model.ViolationActionStrike
			}
			// The upstream classifier over-refuses lenient categories, so a
			// customer who reaches the ban count by them is suspended and an
			// operator decides on the ban.
			banReview = banDue && lenient && !warn
		}
	}
	if err := model.CreateViolationRecord(&record); err != nil {
		return err
	}
	switch record.Action {
	case model.ViolationActionWarn:
		// A warning suspends no one, so only the refusals of its own incident,
		// within warningMergeSeconds, merge into it; a later refusal is judged
		// anew.
		if err := model.ShortenViolationMerge(record.UserId, now, now-mergeSeconds+warningMergeSeconds); err != nil {
			return err
		}
	case model.ViolationActionStrike:
		// A strike that suspends no one leaves the customer sending, so only
		// the refusals within minViolationMergeSeconds, the retries of its
		// own incident, merge into it; a later refusal is the next strike.
		if err := model.ShortenViolationMerge(record.UserId, now, now-mergeSeconds+minViolationMergeSeconds); err != nil {
			return err
		}
	}
	// Refused messages are kept for review only as long as strikes count.
	if err := model.ClearViolationExcerpts(now - int64(setting.StrikeWindowDays)*86400); err != nil {
		common.SysError(common.LogText("violation guard: failed to clear expired refused messages: %s", err.Error()))
	}
	common.SysLog(common.LogText("violation guard: upstream refused a request of user %d (category %q); action %s in %s mode", record.UserId, record.Category, record.Action, record.Mode))

	violationGuardState.Lock()
	violationGuardState.generation++
	if violationGuardState.loaded && record.ConversationKey != "" {
		if violationGuardState.conversations[record.UserId] == nil {
			violationGuardState.conversations[record.UserId] = map[string]model.RefusedConversation{}
		}
		conversation, seen := violationGuardState.conversations[record.UserId][record.ConversationKey]
		conversation.RefusedAt = now
		conversation.Blocked = conversation.Blocked || seen || !setting.LenientCategory(record.Category)
		if !seen {
			conversation.ModelName, conversation.Category, conversation.Message = record.ModelName, record.Category, record.Excerpt
		}
		violationGuardState.conversations[record.UserId][record.ConversationKey] = conversation
	}
	if violationGuardState.loaded && record.Action == model.ViolationActionClientCheck {
		since := now - operation_setting.ClientCheckWindowSeconds
		checks := slices.DeleteFunc(violationGuardState.clientChecks[record.UserId], func(refusedAt int64) bool { return refusedAt <= since })
		violationGuardState.clientChecks[record.UserId] = append(checks, now)
	}
	if violationGuardState.loaded && record.Action == model.ViolationActionModelRefusal {
		since := now - operation_setting.ModelRefusalWindowSeconds
		refusals := slices.DeleteFunc(violationGuardState.modelRefusals[record.UserId], func(refusedAt int64) bool { return refusedAt <= since })
		violationGuardState.modelRefusals[record.UserId] = append(refusals, now)
	}
	violationGuardState.Unlock()

	if record.Mode != operation_setting.ViolationGuardModeEnforce {
		return nil
	}
	switch record.Action {
	case model.ViolationActionSuspend:
		until := now + int64(setting.SuspendHours)*3600
		if err := model.SuspendUserForViolation(record.UserId, until); err != nil {
			return err
		}
		violationGuardState.Lock()
		violationGuardState.generation++
		if violationGuardState.loaded {
			violationGuardState.suspendedUntil[record.UserId] = until
		}
		violationGuardState.Unlock()
	case model.ViolationActionBan:
		disabled := model.User{Id: record.UserId, Status: common.UserStatusDisabled}
		if err := disabled.Update(false); err != nil {
			return err
		}
		if err := model.InvalidateUserTokensCache(record.UserId); err != nil {
			common.SysError(common.LogText("violation guard: failed to invalidate tokens cache for user %d: %s", record.UserId, err.Error()))
		}
	}
	if record.Action == model.ViolationActionSuspend || record.Action == model.ViolationActionBan || record.Action == model.ViolationActionStrike && setting.SuspendHours > 0 || banReview {
		notifyViolationGuard(setting, user, record, banReview)
	}
	return nil
}

// ForgiveViolations lifts a user's suspension and lets the user resend
// refused conversations; earlier strikes stop counting. It does not re-enable
// an account the guard disabled.
func ForgiveViolations(userId int) error {
	if err := model.ForgiveUserViolations(userId, common.GetTimestamp()); err != nil {
		return err
	}
	releaseRiskGateHolds(userId)
	// The customer's sessions are released from the models a fallback pinned
	// them to, so a lift returns them to the model they asked for.
	ForgetFallbacks(userId)
	violationGuardState.Lock()
	defer violationGuardState.Unlock()
	violationGuardState.generation++
	delete(violationGuardState.suspendedUntil, userId)
	delete(violationGuardState.conversations, userId)
	delete(violationGuardState.clientChecks, userId)
	delete(violationGuardState.modelRefusals, userId)
	return nil
}

// humanMessages returns the user messages of a request that a person wrote,
// oldest first. Tool results, and the <system-reminder> blocks clients such as
// Claude Code inject, are not human text; messages left empty are dropped.
func humanMessages(request dto.Request) []string {
	var messages []string
	switch request := request.(type) {
	case *dto.ClaudeRequest:
		for i := range request.Messages {
			message := &request.Messages[i]
			if message.Role != "user" {
				continue
			}
			if message.IsStringContent() {
				messages = append(messages, humanMessageText([]string{message.GetStringContent()}))
				continue
			}
			parts, err := message.ParseContent()
			if err != nil {
				continue
			}
			texts := make([]string, 0, len(parts))
			for _, part := range parts {
				if part.Type == "text" {
					texts = append(texts, part.GetText())
				}
			}
			messages = append(messages, humanMessageText(texts))
		}
	case *dto.GeneralOpenAIRequest:
		for i := range request.Messages {
			message := &request.Messages[i]
			if message.Role != "user" {
				continue
			}
			texts := []string{}
			for _, part := range message.ParseContent() {
				if part.Type == dto.ContentTypeText {
					texts = append(texts, part.Text)
				}
			}
			messages = append(messages, humanMessageText(texts))
		}
	case *dto.OpenAIResponsesRequest:
		messages = responsesHumanMessages(request.Input)
	case *dto.OpenAIResponsesCompactionRequest:
		messages = responsesHumanMessages(request.Input)
	}
	return slices.DeleteFunc(messages, func(message string) bool { return message == "" })
}

// responsesHumanMessages returns the user messages of a Responses API input,
// oldest first: the input itself when it is a string, otherwise the input_text
// parts of each user message item. Tool outputs, reasoning and developer
// items are not human text, as tool results are not in a Claude request.
func responsesHumanMessages(input []byte) []string {
	if common.GetJsonType(input) == "string" {
		var text string
		if common.Unmarshal(input, &text) != nil {
			return nil
		}
		return []string{humanMessageText([]string{text})}
	}
	var items []dto.Input
	if common.Unmarshal(input, &items) != nil {
		return nil
	}
	var messages []string
	for _, item := range items {
		if item.Role != "user" || (item.Type != "" && item.Type != "message") {
			continue
		}
		switch common.GetJsonType(item.Content) {
		case "string":
			var text string
			if common.Unmarshal(item.Content, &text) == nil {
				messages = append(messages, humanMessageText([]string{text}))
			}
		case "array":
			var parts []dto.MediaInput
			if common.Unmarshal(item.Content, &parts) != nil {
				continue
			}
			texts := make([]string, 0, len(parts))
			for _, part := range parts {
				if part.Type == "input_text" {
					texts = append(texts, part.Text)
				}
			}
			messages = append(messages, humanMessageText(texts))
		}
	}
	return messages
}

// violationConversationKeys fingerprints a conversation by its human
// messages. The i-th key covers the first i of them, so a later request in the
// same conversation reproduces every earlier key, while another conversation
// that happens to repeat one message does not.
func violationConversationKeys(messages []string) []string {
	hash := sha256.New()
	keys := make([]string, 0, len(messages))
	var length [8]byte
	for _, message := range messages {
		binary.LittleEndian.PutUint64(length[:], uint64(len(message)))
		hash.Write(length[:])
		hash.Write([]byte(message))
		keys = append(keys, hex.EncodeToString(hash.Sum(nil)))
	}
	return keys
}

// clientCaptions are whole text blocks that agent clients write into the
// user turn themselves. Only an exact match is skipped, so nothing a person
// writes can hide behind one.
var clientCaptions = []string{
	// The caption before images that a tool returned, sent as a user message.
	"Attached image(s) from tool result:",
}

// clientClockReading matches the three-line clock reading that DeepSeek
// Harness's time-context plugin appends to a turn, usually as a user message
// of its own:
//
//	Time sampled while preparing turn 2, step 1: 2026-11-06T13:32:05+08:00[Asia/Shanghai]
//	Browser time zone for this request: Asia/Shanghai. Interpret otherwise-unqualified dates and times in this zone.
//	Elapsed since the preceding model-visible message: 18m 24s.
//
// Every variable part is a number, a timestamp, a zone name or a duration, so
// removing a match removes nothing a person could have written.
var clientClockReading = regexp.MustCompile(`(?m)^Time sampled while preparing turn \d+, step \d+: ` +
	`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})\[[A-Za-z0-9_+/-]{1,64}\]\n` +
	`Browser time zone for this request: (?:[A-Za-z0-9_+/-]{1,64}\. Interpret otherwise-unqualified dates and times in this zone|` +
	`(?:mixed \[[A-Za-z0-9_+/",-]{0,512}\]|unavailable)\. Ask the user to clarify otherwise-unqualified dates and times)\.\n` +
	`Elapsed since the preceding (?:model-visible message|step context): (?:unavailable|(?:\d+d )?(?:\d+h )?(?:\d+m )?\d+s)\.$`)

// clientModelSwitch matches the line an agent client writes into the user
// turn when the session moves to another model, the whole of refusal 159:
//
//	[model changed: assistant turns above this point were generated by mingtone/deepseek-v4.1-flash; the session continues with new11/claude-haiku-5-5]
//
// Its only variable parts are two model names without spaces.
var clientModelSwitch = regexp.MustCompile(`(?m)^\[model changed: assistant turns above this point were generated by ` +
	`[^\s;\]]{1,128}; the session continues with [^\s;\]]{1,128}\]$`)

// systemReminder matches one complete <system-reminder> block, including the
// ones hooks and clients write with attributes, such as
// <system-reminder data-role="user-context">. Clients put these before the
// person's text in the same block too, as in refusal 160.
var systemReminder = regexp.MustCompile(`(?s)<system-reminder(?:\s[^>]*)?>.*?</system-reminder>`)

// humanMessageText joins the text blocks of one user message that a person
// wrote, leaving out complete <system-reminder> blocks wherever they appear,
// client captions, client clock readings and client model switch notes.
func humanMessageText(texts []string) string {
	var builder strings.Builder
	for _, text := range texts {
		text = clientClockReading.ReplaceAllString(text, "")
		text = clientModelSwitch.ReplaceAllString(text, "")
		trimmed := strings.TrimSpace(systemReminder.ReplaceAllString(text, ""))
		if trimmed == "" || slices.Contains(clientCaptions, trimmed) {
			continue
		}
		builder.WriteString(trimmed)
		builder.WriteByte('\n')
	}
	return builder.String()
}
