package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestClaudeCodeSessionID(t *testing.T) {
	t.Parallel()
	const session = "0f8fad5b-d9cb-469f-a165-70867728950e"
	tests := []struct {
		name   string
		userID string
		want   string
	}{
		{
			name:   "structured user id",
			userID: `{"device_id":"ab12","account_uuid":"","session_id":"` + session + `"}`,
			want:   session,
		},
		{
			name:   "legacy user id",
			userID: "user_9f86d081884c7d65_account_6ba7b810-9dad-11d1-80b4-00c04fd430c8_session_" + session,
			want:   session,
		},
		{
			name:   "upper case uuid is normalized",
			userID: "user_x_account__session_0F8FAD5B-D9CB-469F-A165-70867728950E",
			want:   session,
		},
		{name: "plain end user id", userID: "customer-42"},
		{name: "session suffix without claude code prefix", userID: "tenant_session_" + session},
		{name: "structured session is not a uuid", userID: `{"session_id":"abc"}`},
		{name: "empty", userID: "  "},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := claudeCodeSessionID(test.userID); got != test.want {
				t.Fatalf("claudeCodeSessionID() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestClaudeChannelAffinityBindsOnSessionID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const session = "0f8fad5b-d9cb-469f-a165-70867728950e"
	rule := operation_setting.ChannelAffinityRule{
		Name:       "claude cli trace",
		ModelRegex: []string{"^claude-.*$"},
		PathRegex:  []string{"/v1/messages"},
		KeySources: []operation_setting.ChannelAffinityKeySource{
			{Type: "gjson", Path: "metadata.user_id"},
		},
		SessionMode:       "prefer",
		IncludeUsingGroup: true,
		IncludeRuleName:   true,
		ParamOverrideTemplate: map[string]any{
			"operations": []any{map[string]any{"mode": "pass_headers"}},
		},
	}
	setting := operation_setting.GetChannelAffinitySetting()
	previous := *setting
	setting.Rules = []operation_setting.ChannelAffinityRule{rule}
	setting.Enabled = true
	t.Cleanup(func() { *setting = previous })

	group := "Claude 满血（可外接）"
	cacheKey := buildChannelAffinityCacheKeySuffix(rule, "claude-opus-5-5", group, session)
	rawUserKey := buildChannelAffinityCacheKeySuffix(rule, "claude-opus-5-5", group, "customer-42")
	cache := getChannelAffinityCache()
	require.NoError(t, cache.SetWithTTL(cacheKey, 26, time.Minute))
	require.NoError(t, cache.SetWithTTL(rawUserKey, 99, time.Minute))
	t.Cleanup(func() {
		_, _ = cache.DeleteMany([]string{cacheKey, rawUserKey})
	})

	deviceA := claudeCodeUserIDBody(t, `{"device_id":"device-a","account_uuid":"acct-a","session_id":"`+session+`"}`)
	deviceB := claudeCodeUserIDBody(t, `{"device_id":"device-b","account_uuid":"acct-b","session_id":"`+session+`"}`)
	for _, body := range []string{deviceA, deviceB} {
		ctx := newClaudeAffinityContext(body)
		channelID, found := GetPreferredChannelByAffinity(ctx, "claude-opus-5-5", group)
		require.True(t, found)
		require.Equal(t, 26, channelID)
		_, applied := ApplyChannelAffinityOverrideTemplate(ctx, map[string]any{})
		require.True(t, applied)
	}

	other := claudeCodeUserIDBody(t, `{"device_id":"device-a","account_uuid":"acct-a","session_id":"11111111-2222-4333-8444-555555555555"}`)
	ctx := newClaudeAffinityContext(other)
	_, found := GetPreferredChannelByAffinity(ctx, "claude-opus-5-5", group)
	require.False(t, found)

	legacy := claudeCodeUserIDBody(t, "user_9f86d081884c7d65_account_6ba7b810-9dad-11d1-80b4-00c04fd430c8_session_"+session)
	ctx = newClaudeAffinityContext(legacy)
	channelID, found := GetPreferredChannelByAffinity(ctx, "claude-opus-5-5", group)
	require.True(t, found)
	require.Equal(t, 26, channelID)

	plain := newClaudeAffinityContext(claudeCodeUserIDBody(t, "customer-42"))
	_, found = GetPreferredChannelByAffinity(plain, "claude-opus-5-5", group)
	require.False(t, found, "a stable end-user id must not select the channel stored under that id")
	require.Equal(t, "prefer", RequestPolicy(plain).SessionMode, "the token's previous channel is still preferred")
	_, applied := ApplyChannelAffinityOverrideTemplate(plain, map[string]any{})
	require.True(t, applied, "the header template still applies when the user id is not a session")
	objectBody := fmt.Sprintf(`{"model":"claude-opus-5-5","metadata":{"user_id":{"session_id":"%s","device_id":"device-a"}}}`, session)
	objectCtx := newClaudeAffinityContext(objectBody)
	_, found = GetPreferredChannelByAffinity(objectCtx, "claude-opus-5-5", group)
	require.False(t, found, "a JSON object user_id must not bind on its nested session_id")
	require.Equal(t, "prefer", RequestPolicy(objectCtx).SessionMode)
	_, applied = ApplyChannelAffinityOverrideTemplate(objectCtx, map[string]any{})
	require.True(t, applied)
	objectCtx.Set("channel_id", 77)
	RecordChannelAffinity(objectCtx, 77)
	objectGot, _, err := cache.Get(cacheKey)
	require.NoError(t, err)
	require.Equal(t, 26, objectGot, "recording an object user_id must not replace the session binding")

	plain.Set("channel_id", 26)
	RecordChannelAffinity(plain, 26)
	got, _, err := cache.Get(rawUserKey)
	require.NoError(t, err)
	require.Equal(t, 99, got, "recording must not bind the channel to the end-user id")
	emptyKey := buildChannelAffinityCacheKeySuffix(rule, "claude-opus-5-5", group, "")
	_, stored, err := cache.Get(emptyKey)
	require.NoError(t, err)
	require.False(t, stored, "a user id without a session must not create a binding")
}

func claudeCodeUserIDBody(t *testing.T, userID string) string {
	t.Helper()
	encoded, err := json.Marshal(userID)
	require.NoError(t, err)
	return fmt.Sprintf(`{"model":"claude-opus-5-5","metadata":{"user_id":%s}}`, encoded)
}

func newClaudeAffinityContext(body string) *gin.Context {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	return ctx
}
