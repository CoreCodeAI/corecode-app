package service

import (
	"bytes"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func resetSessionExclusiveMemoryForTest(t *testing.T) {
	t.Helper()
	sessionExclusiveMemoryStore.Lock()
	sessionExclusiveMemoryStore.entries = make(map[string]sessionExclusiveMemoryEntry)
	sessionExclusiveMemoryStore.Unlock()
	t.Cleanup(func() {
		sessionExclusiveMemoryStore.Lock()
		sessionExclusiveMemoryStore.entries = make(map[string]sessionExclusiveMemoryEntry)
		sessionExclusiveMemoryStore.Unlock()
	})
}

func newSessionExclusiveContext(t *testing.T, body string, userID, tokenID int, usingGroup string, meta channelAffinityMeta) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewBufferString(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(ctx, constant.ContextKeyUserId, userID)
	common.SetContextKey(ctx, constant.ContextKeyTokenId, tokenID)
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyUsingGroup, usingGroup)
	meta.UsingGroup = usingGroup
	if meta.AffinityValue == "" {
		meta.AffinityValue = "session-key"
	}
	if meta.TTLSeconds == 0 {
		meta.TTLSeconds = 60
	}
	setChannelAffinityContext(ctx, meta)
	return ctx
}

func TestSessionExclusiveBindingKeyScopesIdentityGroupAndSession(t *testing.T) {
	resetSessionExclusiveMemoryForTest(t)
	base := newSessionExclusiveContext(t, `{}`, 7, 11, "default", channelAffinityMeta{})
	key := buildSessionExclusiveBindingKey(base, "default", "session-a")
	require.NotEmpty(t, key)
	assert.Equal(t, key, buildSessionExclusiveBindingKey(base, "default", "session-a"))

	otherToken := newSessionExclusiveContext(t, `{}`, 7, 12, "default", channelAffinityMeta{})
	assert.NotEqual(t, key, buildSessionExclusiveBindingKey(otherToken, "default", "session-a"))
	otherUser := newSessionExclusiveContext(t, `{}`, 8, 11, "default", channelAffinityMeta{})
	assert.NotEqual(t, key, buildSessionExclusiveBindingKey(otherUser, "default", "session-a"))
	assert.NotEqual(t, key, buildSessionExclusiveBindingKey(base, "vip", "session-a"))
	assert.NotEqual(t, key, buildSessionExclusiveBindingKey(base, "default", "session-b"))
}

func TestSessionExclusiveBindingClaimKeepsFirstOwner(t *testing.T) {
	resetSessionExclusiveMemoryForTest(t)
	key := "new-api:session_exclusive_binding:v1:test-claim"
	claimed, stored, err := claimSessionExclusiveBinding(key, sessionExclusiveBinding{ChannelID: 4, Group: "default", Exclusive: true}, time.Minute)
	require.NoError(t, err)
	require.True(t, claimed)
	assert.Equal(t, 4, stored.ChannelID)

	claimed, stored, err = claimSessionExclusiveBinding(key, sessionExclusiveBinding{ChannelID: 9, Group: "default", Exclusive: false}, time.Minute)
	require.NoError(t, err)
	assert.False(t, claimed, "an existing binding must never be overwritten")
	assert.Equal(t, 4, stored.ChannelID)
	assert.True(t, stored.Exclusive)

	got, found, err := getSessionExclusiveBinding(key)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, 4, got.ChannelID)
}

func TestSessionExclusiveDetectsSignedConversationHistory(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want bool
	}{
		{name: "plain messages", body: `{"messages":[{"role":"user","content":"hello"}]}`, want: false},
		{
			name: "claude signed thinking",
			body: `{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"x","signature":"sig"}]}]}`,
			want: true,
		},
		{
			name: "claude redacted thinking",
			body: `{"messages":[{"role":"assistant","content":[{"type":"redacted_thinking","data":"opaque"}]}]}`,
			want: true,
		},
		{
			name: "responses encrypted reasoning",
			body: `{"input":[{"type":"reasoning","encrypted_content":"opaque"}]}`,
			want: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newSessionExclusiveContext(t, tc.body, 1, 2, "default", channelAffinityMeta{})
			assert.Equal(t, tc.want, requestHasSignedHistory(ctx))
		})
	}
}

func TestSessionExclusiveFinalizeFailsClosedAndFiltersOrdinarySessions(t *testing.T) {
	resetSessionExclusiveMemoryForTest(t)
	signedBody, err := common.Marshal(map[string]any{
		"messages": []any{map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "thinking", "signature": "sig"}}}},
	})
	require.NoError(t, err)

	ctx := newSessionExclusiveContext(t, string(signedBody), 3, 5, "default", channelAffinityMeta{})
	state := &sessionExclusiveState{Affected: true, Thinking: true}
	constraints := &dto.ChannelConstraints{}
	selectErr := finalizeSessionExclusiveSelection(ctx, state, "claude-test", "default", 0, false, constraints)
	require.NotNil(t, selectErr)
	assert.Equal(t, http.StatusBadRequest, selectErr.StatusCode)
	assert.Equal(t, types.ErrorCodeNewConversationRequired, selectErr.Code)
	assert.True(t, state.FailClosed)
	state.finishReservation(nil)

	noHistoryCtx := newSessionExclusiveContext(t, `{"messages":[{"role":"user","content":"hi"}]}`, 3, 5, "default", channelAffinityMeta{})
	noHistoryState := &sessionExclusiveState{Affected: true}
	noHistoryConstraints := &dto.ChannelConstraints{}
	require.Nil(t, finalizeSessionExclusiveSelection(noHistoryCtx, noHistoryState, "claude-test", "default", 0, false, noHistoryConstraints))
	assert.False(t, noHistoryState.Bound)
	noHistoryState.finishReservation(nil)
	assert.Empty(t, noHistoryConstraints.Filters, "an unbound new session may choose an exclusive channel")

	boundKey := buildSessionExclusiveBindingKey(noHistoryCtx, "default", "session-key")
	claimSessionExclusiveBinding(boundKey, sessionExclusiveBinding{ChannelID: 12, Group: "default", Exclusive: false}, time.Minute)
	ordinaryState := &sessionExclusiveState{Affected: true}
	ordinaryConstraints := &dto.ChannelConstraints{}
	require.Nil(t, finalizeSessionExclusiveSelection(noHistoryCtx, ordinaryState, "claude-test", "default", 0, false, ordinaryConstraints))
	assert.True(t, ordinaryState.Bound)
	assert.False(t, ordinaryState.ExclusiveBound)
	require.Len(t, ordinaryConstraints.Filters, 1)
	assert.Equal(t, dto.FilterExcludeSessionExclusive, ordinaryConstraints.Filters[0].Kind)

	sessionExclusiveMemoryStore.Lock()
	delete(sessionExclusiveMemoryStore.entries, boundKey)
	sessionExclusiveMemoryStore.Unlock()
	claimSessionExclusiveBinding(boundKey, sessionExclusiveBinding{ChannelID: 15, Group: "default", Exclusive: true}, time.Minute)
	exclusiveState := &sessionExclusiveState{Affected: true}
	exclusiveConstraints := &dto.ChannelConstraints{}
	require.Nil(t, finalizeSessionExclusiveSelection(noHistoryCtx, exclusiveState, "claude-test", "default", 0, false, exclusiveConstraints))
	assert.True(t, exclusiveState.Bound)
	assert.True(t, exclusiveState.ExclusiveBound)
	assert.Empty(t, exclusiveConstraints.Filters)
}

func createSessionExclusiveChannel(t *testing.T, db *gorm.DB, id int, group, modelName string, priority int64, exclusive bool) {
	t.Helper()
	weight := uint(100)
	settingJSON := `{}`
	if exclusive {
		settingJSON = `{"session_exclusive":true}`
	}
	priorityPtr := priority
	require.NoError(t, db.Create(&model.Channel{
		Id:       id,
		Type:     constant.ChannelTypeOpenAI,
		Key:      "test-only",
		Status:   common.ChannelStatusEnabled,
		Name:     "channel",
		Weight:   &weight,
		Models:   modelName,
		Group:    group,
		Priority: &priorityPtr,
		Setting:  &settingJSON,
	}).Error)
	require.NoError(t, db.Create(&model.Ability{
		Group:     group,
		Model:     modelName,
		ChannelId: id,
		Enabled:   true,
		Priority:  &priorityPtr,
		Weight:    weight,
	}).Error)
}

func selectForSessionKey(t *testing.T, key, body string) (*gin.Context, *model.Channel, *ChannelSelectError) {
	t.Helper()
	ctx := newSessionExclusiveContext(t, body, 21, 31, "default", channelAffinityMeta{AffinityValue: key})
	channel, _, selectErr := SelectChannelForRequest(ctx, "exclusive-test-model", &RetryParam{
		Ctx: ctx, TokenGroup: "default", ModelName: "exclusive-test-model",
	})
	return ctx, channel, selectErr
}

func TestSessionExclusiveConcurrentFirstTurn(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			resetSessionExclusiveMemoryForTest(t)
			db := setupChannelSelectAutoGroupsTest(t)
			createSessionExclusiveChannel(t, db, 501, "default", "exclusive-test-model", 100, true)
			model.InitChannelCache()
			old, enabled := common.RDB, common.RedisEnabled
			t.Cleanup(func() { common.RDB, common.RedisEnabled = old, enabled })
			common.RedisEnabled = backend == "redis"
			if common.RedisEnabled {
				srv := miniredis.RunT(t)
				client := redis.NewClient(&redis.Options{Addr: srv.Addr()})
				t.Cleanup(func() { client.Close() })
				common.RDB = client
			}
			first, _, err := selectForSessionKey(t, "same", `{}`)
			require.Nil(t, err)
			second, ch, conflict := selectForSessionKey(t, "same", `{}`)
			require.Nil(t, ch)
			require.NotNil(t, conflict)
			assert.Equal(t, http.StatusConflict, conflict.StatusCode)
			ReleaseSessionFirstTurn(second)
			ReleaseSessionFirstTurn(first)
			winner, ch, err := selectForSessionKey(t, "same", `{}`)
			require.Nil(t, err)
			RecordSessionExclusiveSuccess(winner, ch.Id)
			ReleaseSessionFirstTurn(winner)
			next, _, err := selectForSessionKey(t, "same", `{}`)
			require.Nil(t, err)
			assert.True(t, getSessionExclusiveState(next).ExclusiveBound)
		})
	}
}

func TestSessionExclusiveLocksExclusiveSessionAcrossPriorityRecoveryAndDisable(t *testing.T) {
	resetSessionExclusiveMemoryForTest(t)
	db := setupChannelSelectAutoGroupsTest(t)
	const modelName = "exclusive-test-model"
	createSessionExclusiveChannel(t, db, 301, "default", modelName, 100, true)
	createSessionExclusiveChannel(t, db, 302, "default", modelName, 50, false)
	model.InitChannelCache()

	require.True(t, model.GroupHasSessionExclusive("default"))
	ctx, channel, selectErr := selectForSessionKey(t, "exclusive-session", `{"messages":[{"role":"user","content":"hi"}]}`)
	require.Nil(t, selectErr)
	require.NotNil(t, channel)
	require.Equal(t, 301, channel.Id)
	RecordSessionExclusiveSuccess(ctx, channel.Id)

	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 302).Update("priority", int64(500)).Error)
	require.NoError(t, db.Model(&model.Ability{}).Where("channel_id = ?", 302).Update("priority", int64(500)).Error)
	model.InitChannelCache()
	ctx, channel, selectErr = selectForSessionKey(t, "exclusive-session", `{"messages":[{"role":"user","content":"hi"}]}`)
	require.Nil(t, selectErr)
	require.NotNil(t, channel)
	assert.Equal(t, 301, channel.Id, "priority recovery must not move a bound exclusive session")

	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 301).Update("status", 2).Error)
	require.NoError(t, db.Model(&model.Ability{}).Where("channel_id = ?", 301).Update("enabled", false).Error)
	model.InitChannelCache()
	_, channel, selectErr = selectForSessionKey(t, "exclusive-session", `{"messages":[{"role":"user","content":"hi"}]}`)
	assert.Nil(t, channel)
	require.NotNil(t, selectErr)
	assert.Equal(t, http.StatusServiceUnavailable, selectErr.StatusCode)
	assert.Equal(t, "session_binding_unavailable", selectErr.Message)
}

func TestSessionExclusiveOrdinarySessionRetriesOrdinaryOnlyAndMissingHistoryFailsClosed(t *testing.T) {
	resetSessionExclusiveMemoryForTest(t)
	db := setupChannelSelectAutoGroupsTest(t)
	const modelName = "exclusive-test-model"
	createSessionExclusiveChannel(t, db, 401, "default", modelName, 50, true)
	createSessionExclusiveChannel(t, db, 402, "default", modelName, 100, false)
	createSessionExclusiveChannel(t, db, 403, "default", modelName, 90, false)
	model.InitChannelCache()

	ctx, channel, selectErr := selectForSessionKey(t, "ordinary-session", `{"messages":[{"role":"user","content":"hi"}]}`)
	require.Nil(t, selectErr)
	require.NotNil(t, channel)
	require.Equal(t, 402, channel.Id)
	RecordSessionExclusiveSuccess(ctx, channel.Id)
	AppendUsedChannel(ctx, channel.Id)

	require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 401).Update("priority", int64(500)).Error)
	require.NoError(t, db.Model(&model.Ability{}).Where("channel_id = ?", 401).Update("priority", int64(500)).Error)
	model.InitChannelCache()
	ctx, channel, selectErr = selectForSessionKey(t, "ordinary-session", `{"messages":[{"role":"user","content":"hi"}]}`)
	require.Nil(t, selectErr)
	require.NotNil(t, channel)
	assert.NotEqual(t, 401, channel.Id, "an ordinary bound session must never enter an exclusive channel")

	retry := 1
	next, _, err := CacheGetRandomSatisfiedChannel(&RetryParam{
		Ctx: ctx, TokenGroup: "default", ModelName: modelName, Retry: &retry,
	})
	require.NoError(t, err)
	require.NotNil(t, next)
	assert.NotEqual(t, 401, next.Id, "ordinary retries must stay on ordinary channels")

	failoverCtx, failoverChannel, failoverErr := selectForSessionKey(t, "failover-session", `{"messages":[{"role":"user","content":"hi"}]}`)
	require.Nil(t, failoverErr)
	require.NotNil(t, failoverChannel)
	require.Equal(t, 401, failoverChannel.Id)
	AppendUsedChannel(failoverCtx, failoverChannel.Id)
	failoverRetry := 1
	fallback, _, err := CacheGetRandomSatisfiedChannel(&RetryParam{
		Ctx: failoverCtx, TokenGroup: "default", ModelName: modelName, Retry: &failoverRetry,
	})
	require.NoError(t, err)
	require.NotNil(t, fallback)
	assert.Equal(t, 402, fallback.Id, "a new unbound session may leave a failed higher tier before its first success")

	signedBody := `{"messages":[{"role":"assistant","content":[{"type":"thinking","signature":"sig"}]}]}`
	_, missingChannel, missingErr := selectForSessionKey(t, "unknown-session", signedBody)
	assert.Nil(t, missingChannel)
	require.NotNil(t, missingErr)
	assert.Equal(t, http.StatusBadRequest, missingErr.StatusCode)
	assert.Equal(t, types.ErrorCodeNewConversationRequired, missingErr.Code)
}
