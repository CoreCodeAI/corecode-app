package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
)

const (
	ginKeySessionExclusiveState     = "session_exclusive_state"
	sessionExclusiveBindingV1Prefix = "new-api:session_exclusive_binding:v1:"
	defaultSessionExclusiveTTL      = 3600
)

type sessionExclusiveBinding struct {
	Pending   string `json:"pending,omitempty"`
	ChannelID int    `json:"channel_id"`
	Group     string `json:"group"`
	Exclusive bool   `json:"exclusive"`
}

type sessionExclusiveMemoryEntry struct {
	binding   sessionExclusiveBinding
	expiresAt time.Time
}

var sessionExclusiveMemoryStore struct {
	sync.Mutex
	entries map[string]sessionExclusiveMemoryEntry
}

type sessionExclusiveState struct {
	Affected    bool
	Reservation string
	// ExplicitlyInitialized distinguishes the first selection from a retry in
	// the same Gin request.
	Initialized bool
	UsingGroup  string
	SessionKey  string
	BindingKey  string
	BindingTTL  time.Duration
	Thinking    bool
	// Continues marks a request that carries an assistant turn, so another
	// request already answered part of the conversation.
	Continues      bool
	FailClosed     bool
	Bound          bool
	ExclusiveBound bool
	Legacy         bool
	Binding        *sessionExclusiveBinding
	// Left is the exclusive binding this request gave up. A success elsewhere
	// replaces it, so the conversation does not return.
	Left              *sessionExclusiveBinding
	SelectedChannelID int
	SelectedGroup     string
}

func getSessionExclusiveState(c *gin.Context) *sessionExclusiveState {
	if c == nil {
		return nil
	}
	if value, ok := c.Get(ginKeySessionExclusiveState); ok {
		if state, ok := value.(*sessionExclusiveState); ok {
			return state
		}
	}
	return nil
}

// SessionExclusiveRequestAffected reports whether the request's token group
// contains a channel that owns session-exclusive conversations. Disabled
// channels still count: other conversations must stay out once they return.
func SessionExclusiveRequestAffected(c *gin.Context, usingGroup string) bool {
	if c == nil {
		return false
	}
	usingGroup = strings.TrimSpace(usingGroup)
	if usingGroup == "" {
		return false
	}
	if usingGroup != "auto" {
		return model.GroupHasSessionExclusive(usingGroup)
	}
	userGroup := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	for _, group := range GetRequestAutoGroups(c, userGroup) {
		if model.GroupHasSessionExclusive(group) {
			return true
		}
	}
	return false
}

func prepareSessionExclusiveState(c *gin.Context, usingGroup string) *sessionExclusiveState {
	if state := getSessionExclusiveState(c); state != nil && state.Initialized {
		return state
	}
	state := &sessionExclusiveState{
		Affected:    SessionExclusiveRequestAffected(c, usingGroup),
		Initialized: true,
		UsingGroup:  usingGroup,
	}
	if state.Affected {
		state.Thinking, state.Continues = requestHistory(c)
	}
	c.Set(ginKeySessionExclusiveState, state)
	return state
}

func finalizeSessionExclusiveSelection(
	c *gin.Context,
	state *sessionExclusiveState,
	modelName string,
	usingGroup string,
	preferredChannelID int,
	preferredFound bool,
	constraints *dto.ChannelConstraints,
) *ChannelSelectError {
	if state == nil || !state.Affected {
		return nil
	}
	meta, _ := getChannelAffinityMeta(c)
	state.SessionKey = strings.TrimSpace(meta.AffinityValue)
	state.BindingKey = buildSessionExclusiveBindingKey(c, usingGroup, state.SessionKey)
	state.BindingTTL = sessionExclusiveBindingTTL(meta)

	if state.BindingKey == "" {
		if state.Thinking && !ordinaryChannelAvailable(c, modelName, usingGroup, constraints) {
			state.FailClosed = true
			return sessionExclusiveBindingUnavailable()
		}
		addExcludeSessionExclusiveFilter(constraints)
		return nil
	}

	binding, found, err := getSessionExclusiveBinding(state.BindingKey)
	if err != nil {
		state.FailClosed = true
		return sessionExclusiveBindingUnavailable()
	}
	if !found {
		pending := sessionExclusiveBinding{Pending: uuid.NewString()}
		won, current, err := claimSessionExclusiveBinding(state.BindingKey, pending, time.Hour)
		if err != nil {
			return sessionExclusiveBindingUnavailable()
		}
		if won {
			state.Reservation = pending.Pending
		} else {
			binding, found = current, true
		}
	}
	if found && binding.Pending != "" {
		if binding.Pending == state.Reservation {
			return nil
		}
		c.Header("Retry-After", "1")
		return &ChannelSelectError{StatusCode: http.StatusConflict, Message: "session_first_turn_in_progress"}
	}
	if found {
		if binding.ChannelID <= 0 {
			return sessionExclusiveBindingUnavailable()
		}
		state.Bound = true
		state.Binding = &binding
		if binding.Exclusive {
			state.ExclusiveBound = true
			return nil
		}
		addExcludeSessionExclusiveFilter(constraints)
		return nil
	}

	// Sessions created before this feature have a legacy rule pin instead of a
	// session-exclusive binding. Trust that pin for the transition so existing
	// conversations keep their owning channel; bind ordinary pins to ordinary
	// traffic so they can never drift into an exclusive channel.
	if preferredFound && preferredChannelID > 0 && !meta.LastChannelFallback {
		channel, err := model.CacheGetChannel(preferredChannelID)
		if err == nil && channel != nil && channel.Status == common.ChannelStatusEnabled {
			if ok, _ := model.ChannelSatisfiesFilters(channel, modelName, constraints.Filters); ok {
				if group := sessionExclusiveChannelGroup(c, usingGroup, modelName, channel.Id); group != "" {
					exclusive := channel.SessionExclusive()
					state.Bound = true
					state.Legacy = true
					state.ExclusiveBound = exclusive
					state.Binding = &sessionExclusiveBinding{ChannelID: channel.Id, Group: group, Exclusive: exclusive}
					if !exclusive {
						addExcludeSessionExclusiveFilter(constraints)
					}
					return nil
				}
			}
		}
	}

	if state.Continues && ordinaryChannelAvailable(c, modelName, usingGroup, constraints) {
		// An exclusive channel refuses turns it did not write. Ordinary
		// channels accept them, whichever channel wrote them.
		addExcludeSessionExclusiveFilter(constraints)
		return nil
	}
	if state.Thinking {
		// Only exclusive channels serve the group. The binding is scoped to
		// the group and expires, so no retry finds one: a 4xx, because
		// clients resend a 409 or a 5xx on their own.
		state.FailClosed = true
		return &ChannelSelectError{
			StatusCode: http.StatusBadRequest, Code: types.ErrorCodeNewConversationRequired,
			MessageID: i18n.MsgDistributorNewConversation, Params: map[string]any{"Group": usingGroup},
		}
	}
	return nil
}

func addExcludeSessionExclusiveFilter(constraints *dto.ChannelConstraints) {
	if constraints == nil {
		return
	}
	for _, filter := range constraints.Filters {
		if filter.Kind == dto.FilterExcludeSessionExclusive {
			return
		}
	}
	constraints.Filters = append(constraints.Filters, dto.ChannelFilter{Kind: dto.FilterExcludeSessionExclusive})
}

// ordinaryChannelAvailable reports whether a channel without session
// exclusivity that this request has not tried can serve it.
func ordinaryChannelAvailable(c *gin.Context, modelName, usingGroup string, constraints *dto.ChannelConstraints) bool {
	filters := slices.Clone(constraints.Filters)
	filters = append(filters, dto.ChannelFilter{Kind: dto.FilterExcludeSessionExclusive})
	if untried := untriedChannelFilters(c, filters); untried != nil {
		filters = untried
	}
	groups := []string{usingGroup}
	if usingGroup == "auto" {
		groups = GetRequestAutoGroups(c, common.GetContextKeyString(c, constant.ContextKeyUserGroup))
	}
	for _, group := range groups {
		if channel, err := model.GetRandomSatisfiedChannel(group, modelName, 0, filters); err == nil && channel != nil {
			return true
		}
	}
	return false
}

// leaveSessionExclusiveOwner sends the rest of the request to ordinary
// channels. It returns false, and changes nothing, when none can serve it.
// An owner that failed or is disabled loses the conversation once another
// channel answers; an owner that only does not serve this request keeps it.
func leaveSessionExclusiveOwner(c *gin.Context, state *sessionExclusiveState, modelName, usingGroup string, constraints *dto.ChannelConstraints) bool {
	if !ordinaryChannelAvailable(c, modelName, usingGroup, constraints) {
		return false
	}
	owner, err := model.CacheGetChannel(state.Binding.ChannelID)
	healthy := err == nil && owner != nil && owner.Status == common.ChannelStatusEnabled
	if !healthy || slices.Contains(triedChannels(c), owner.Id) {
		state.Left = state.Binding
	}
	state.Bound, state.ExclusiveBound, state.Binding = false, false, nil
	addExcludeSessionExclusiveFilter(constraints)
	return true
}

func sessionExclusiveBindingUnavailable() *ChannelSelectError {
	return &ChannelSelectError{StatusCode: http.StatusServiceUnavailable, Message: "session_binding_unavailable"}
}

func sessionExclusiveBindingTTL(meta channelAffinityMeta) time.Duration {
	ttlSeconds := meta.TTLSeconds
	if ttlSeconds <= 0 {
		if setting := operation_setting.GetChannelAffinitySetting(); setting != nil {
			ttlSeconds = setting.DefaultTTLSeconds
		}
	}
	if ttlSeconds <= 0 {
		ttlSeconds = defaultSessionExclusiveTTL
	}
	return time.Duration(ttlSeconds) * time.Second
}

func sessionExclusiveBindingRedisEnabled() bool {
	return common.RedisEnabled && common.RDB != nil
}

func buildSessionExclusiveBindingKey(c *gin.Context, usingGroup string, sessionKey string) string {
	if c == nil || strings.TrimSpace(sessionKey) == "" {
		return ""
	}
	userID := c.GetInt(string(constant.ContextKeyUserId))
	tokenID := c.GetInt(string(constant.ContextKeyTokenId))
	if userID <= 0 && tokenID <= 0 {
		return ""
	}
	endUser, _ := ClientEndUser(c)
	identity := strconv.Itoa(userID) + "\x00" + strconv.Itoa(tokenID) + "\x00" +
		strings.TrimSpace(usingGroup) + "\x00" + endUser + "\x00" + sessionKey
	sum := sha256.Sum256([]byte(identity))
	return sessionExclusiveBindingV1Prefix + hex.EncodeToString(sum[:])
}

func getSessionExclusiveBinding(key string) (sessionExclusiveBinding, bool, error) {
	var binding sessionExclusiveBinding
	if sessionExclusiveBindingRedisEnabled() {
		raw, err := common.RDB.Get(context.Background(), key).Result()
		if errors.Is(err, redis.Nil) {
			return binding, false, nil
		}
		if err != nil {
			return binding, false, err
		}
		if err := common.Unmarshal([]byte(raw), &binding); err != nil {
			return binding, false, err
		}
		return binding, true, nil
	}
	now := time.Now()
	sessionExclusiveMemoryStore.Lock()
	defer sessionExclusiveMemoryStore.Unlock()
	entry, ok := sessionExclusiveMemoryStore.entries[key]
	if !ok {
		return binding, false, nil
	}
	if now.After(entry.expiresAt) {
		delete(sessionExclusiveMemoryStore.entries, key)
		return binding, false, nil
	}
	return entry.binding, true, nil
}

func claimSessionExclusiveBinding(key string, binding sessionExclusiveBinding, ttl time.Duration) (bool, sessionExclusiveBinding, error) {
	if ttl <= 0 {
		ttl = defaultSessionExclusiveTTL * time.Second
	}
	if sessionExclusiveBindingRedisEnabled() {
		raw, err := common.Marshal(binding)
		if err != nil {
			return false, binding, err
		}
		ok, err := common.RDB.SetNX(context.Background(), key, raw, ttl).Result()
		if err != nil {
			return false, binding, err
		}
		if ok {
			return true, binding, nil
		}
		existing, found, err := getSessionExclusiveBinding(key)
		if err != nil {
			return false, binding, err
		}
		if !found {
			return false, binding, errors.New("session reservation expired")
		}
		return false, existing, nil
	}
	now := time.Now()
	sessionExclusiveMemoryStore.Lock()
	defer sessionExclusiveMemoryStore.Unlock()
	if sessionExclusiveMemoryStore.entries == nil {
		sessionExclusiveMemoryStore.entries = make(map[string]sessionExclusiveMemoryEntry)
	}
	if entry, ok := sessionExclusiveMemoryStore.entries[key]; ok && now.Before(entry.expiresAt) {
		return false, entry.binding, nil
	}
	sessionExclusiveMemoryStore.entries[key] = sessionExclusiveMemoryEntry{binding: binding, expiresAt: now.Add(ttl)}
	return true, binding, nil
}

// A slow request must never replace or release a newer reservation or binding.
var finishFirstTurn = redis.NewScript(`
if redis.call('get', KEYS[1]) ~= ARGV[1] then return 0 end
if ARGV[2] == '' then return redis.call('del', KEYS[1]) end
redis.call('psetex', KEYS[1], ARGV[3], ARGV[2])
return 1`)

func (s *sessionExclusiveState) finishReservation(binding *sessionExclusiveBinding) bool {
	owner := s.Reservation
	s.Reservation = ""
	return s.replaceBinding(sessionExclusiveBinding{Pending: owner}, binding)
}

// replaceBinding stores binding, or deletes the entry when it is nil, only
// while the entry still holds expected.
func (s *sessionExclusiveState) replaceBinding(expected sessionExclusiveBinding, binding *sessionExclusiveBinding) bool {
	if sessionExclusiveBindingRedisEnabled() {
		before, err := common.Marshal(expected)
		if err != nil {
			return false
		}
		var after []byte
		if binding != nil {
			after, err = common.Marshal(binding)
			if err != nil {
				return false
			}
		}
		n, err := finishFirstTurn.Run(context.Background(), common.RDB, []string{s.BindingKey}, before, string(after), s.BindingTTL.Milliseconds()).Int()
		return err == nil && n == 1
	}
	sessionExclusiveMemoryStore.Lock()
	defer sessionExclusiveMemoryStore.Unlock()
	entry := sessionExclusiveMemoryStore.entries[s.BindingKey]
	if entry.binding != expected || !entry.expiresAt.After(time.Now()) {
		return false
	}
	if binding == nil {
		delete(sessionExclusiveMemoryStore.entries, s.BindingKey)
	} else {
		sessionExclusiveMemoryStore.entries[s.BindingKey] = sessionExclusiveMemoryEntry{binding: *binding, expiresAt: time.Now().Add(s.BindingTTL)}
	}
	return true
}

// ReleaseSessionFirstTurn frees an unfinished turn on every request exit.
func ReleaseSessionFirstTurn(c *gin.Context) {
	if s := getSessionExclusiveState(c); s != nil && s.Reservation != "" {
		s.finishReservation(nil)
	}
}

func touchSessionExclusiveBinding(key string, ttl time.Duration) {
	if key == "" || ttl <= 0 {
		return
	}
	if sessionExclusiveBindingRedisEnabled() {
		_ = common.RDB.Expire(context.Background(), key, ttl).Err()
		return
	}
	now := time.Now()
	sessionExclusiveMemoryStore.Lock()
	if current, exists := sessionExclusiveMemoryStore.entries[key]; exists && current.expiresAt.After(now) {
		current.expiresAt = now.Add(ttl)
		sessionExclusiveMemoryStore.entries[key] = current
	}
	sessionExclusiveMemoryStore.Unlock()
}

// selectBoundSessionExclusiveChannel resolves the channel owned by an
// exclusive session. A recovered higher priority never moves the session. An
// error means the owner cannot serve this request, and the caller then asks
// leaveSessionExclusiveOwner for another channel.
func selectBoundSessionExclusiveChannel(
	c *gin.Context,
	state *sessionExclusiveState,
	modelName string,
	usingGroup string,
	filters []dto.ChannelFilter,
) (*model.Channel, string, *ChannelSelectError) {
	if state == nil || !state.Affected || !state.Bound || !state.ExclusiveBound || state.Binding == nil {
		return nil, "", nil
	}
	channel, err := model.CacheGetChannel(state.Binding.ChannelID)
	if err != nil || channel == nil || channel.Status != common.ChannelStatusEnabled {
		return nil, "", sessionExclusiveBindingUnavailable()
	}
	if ok, _ := model.ChannelSatisfiesFilters(channel, modelName, filters); !ok {
		return nil, "", sessionExclusiveBindingUnavailable()
	}
	group := resolveSessionBindingGroup(c, usingGroup, modelName, state.Binding, channel.Id)
	if group == "" {
		return nil, "", sessionExclusiveBindingUnavailable()
	}
	if usingGroup == "auto" {
		common.SetContextKey(c, constant.ContextKeyAutoGroup, group)
	}
	state.SelectedChannelID = channel.Id
	state.SelectedGroup = group
	return channel, group, nil
}

func resolveSessionBindingGroup(c *gin.Context, usingGroup string, modelName string, binding *sessionExclusiveBinding, channelID int) string {
	usingGroup = strings.TrimSpace(usingGroup)
	if usingGroup == "auto" {
		userGroup := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
		autoGroups := GetRequestAutoGroups(c, userGroup)
		if binding != nil && binding.Group != "" {
			for _, group := range autoGroups {
				if group == binding.Group && model.IsChannelEnabledForGroupModel(group, modelName, channelID) {
					return group
				}
			}
			return ""
		}
		for _, group := range autoGroups {
			if model.IsChannelEnabledForGroupModel(group, modelName, channelID) {
				return group
			}
		}
		return ""
	}
	if binding != nil && binding.Group != "" && binding.Group != usingGroup {
		return ""
	}
	if !model.IsChannelEnabledForGroupModel(usingGroup, modelName, channelID) {
		return ""
	}
	return usingGroup
}

func sessionExclusiveChannelGroup(c *gin.Context, usingGroup string, modelName string, channelID int) string {
	return resolveSessionBindingGroup(c, usingGroup, modelName, nil, channelID)
}

// RecordSessionExclusiveSuccess records the bound session after an upstream
// accepted the request on the given channel. Persistent connections that stay
// on one locked channel call this directly when the first response arrives.
func RecordSessionExclusiveSuccess(c *gin.Context, channelID int) {
	recordSessionExclusiveSuccessOnChannel(c, channelID)
}

func recordSessionExclusiveSuccess(c *gin.Context) {
	recordSessionExclusiveSuccessOnChannel(c, c.GetInt("channel_id"))
}

func recordSessionExclusiveSuccessOnChannel(c *gin.Context, channelID int) {
	state := getSessionExclusiveState(c)
	if state == nil || !state.Affected || state.BindingKey == "" {
		return
	}
	if channelID <= 0 {
		channelID = state.SelectedChannelID
	}
	if channelID <= 0 {
		return
	}
	channel, err := model.CacheGetChannel(channelID)
	if err != nil || channel == nil {
		return
	}
	group := state.SelectedGroup
	if group == "" || group == "auto" {
		group = common.GetContextKeyString(c, constant.ContextKeyAutoGroup)
	}
	if group == "" {
		group = state.UsingGroup
	}
	if state.Bound && state.ExclusiveBound && state.Binding != nil {
		if state.Binding.ChannelID != channel.Id {
			logger.LogError(c, common.LogText("session exclusive binding mismatch: bound=%d selected=%d", state.Binding.ChannelID, channel.Id))
			return
		}
		if state.Binding.Group != "" {
			group = state.Binding.Group
		}
	}
	binding := sessionExclusiveBinding{ChannelID: channel.Id, Group: group, Exclusive: channel.SessionExclusive()}
	if state.Bound && state.ExclusiveBound {
		binding.Exclusive = true
	}
	if state.Reservation != "" {
		if !state.finishReservation(&binding) {
			logger.LogError(c, "session reservation lost")
			return
		}
		state.Binding, state.Bound, state.ExclusiveBound = &binding, true, binding.Exclusive
		return
	}
	if left := state.Left; left != nil {
		state.Left = nil
		if state.replaceBinding(*left, &binding) {
			state.Binding, state.Bound, state.ExclusiveBound = &binding, true, binding.Exclusive
			return
		}
		// The binding expired or a concurrent request replaced it first.
	}
	claimed, actual, err := claimSessionExclusiveBinding(state.BindingKey, binding, state.BindingTTL)
	if err != nil {
		logger.LogError(c, common.LogText("session exclusive binding claim failed: err=%v", err))
		return
	}
	if claimed {
		state.Binding = &binding
		state.Bound = true
		state.ExclusiveBound = binding.Exclusive
		return
	}
	if actual.Pending != "" || (actual.Exclusive != state.ExclusiveBound && state.Bound) {
		return
	}
	state.Binding = &actual
	state.Bound = true
	state.ExclusiveBound = actual.Exclusive
	touchSessionExclusiveBinding(state.BindingKey, state.BindingTTL)
}

// requestHistory reports whether the request's conversation history carries
// signed thinking/reasoning blocks, and whether it carries any turn an
// upstream wrote. An exclusive channel may refuse either from another upstream.
func requestHistory(c *gin.Context) (signed, continues bool) {
	if c == nil || c.Request == nil {
		return false, false
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil || storage == nil {
		return false, false
	}
	raw, err := storage.Bytes()
	if err != nil || len(raw) == 0 {
		return false, false
	}
	var body struct {
		Messages []any `json:"messages"`
		Input    []any `json:"input"`
	}
	if err := common.Unmarshal(raw, &body); err != nil {
		return false, false
	}
	signed = containsSignedHistory(body.Messages) || containsSignedHistory(body.Input)
	return signed, signed || hasAssistantTurn(body.Messages) || hasAssistantTurn(body.Input)
}

func hasAssistantTurn(turns []any) bool {
	return slices.ContainsFunc(turns, func(turn any) bool {
		message, _ := turn.(map[string]any)
		return message["role"] == "assistant"
	})
}

func containsSignedHistory(value any) bool {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if containsSignedHistory(item) {
				return true
			}
		}
	case map[string]any:
		typ, _ := v["type"].(string)
		switch typ {
		case "thinking":
			if nonEmptyJSONString(v["signature"]) {
				return true
			}
		case "redacted_thinking":
			if nonEmptyJSONString(v["data"]) || nonEmptyJSONString(v["signature"]) {
				return true
			}
		case "reasoning":
			if nonEmptyJSONString(v["encrypted_content"]) || nonEmptyJSONString(v["signature"]) {
				return true
			}
		}
		if nonEmptyJSONString(v["encrypted_content"]) {
			return true
		}
		for _, item := range v {
			if containsSignedHistory(item) {
				return true
			}
		}
	}
	return false
}

func nonEmptyJSONString(value any) bool {
	s, ok := value.(string)
	return ok && strings.TrimSpace(s) != ""
}
