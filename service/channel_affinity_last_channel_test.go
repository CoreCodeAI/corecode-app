package service

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

var lastChannelTestSeq atomic.Int64

// lastChannelTestContext builds a request context the way the distributor does
// by the time it records a channel: a token id, the model, and the group.
func lastChannelTestContext(t *testing.T, session, model string) *gin.Context {
	t.Helper()
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	ctx.Request.Header.Set("X-Session", session)
	ctx.Set(string(constant.ContextKeyTokenId), int(lastChannelTestSeq.Add(1)))
	ctx.Set("original_model", model)
	common.SetContextKey(ctx, constant.ContextKeyUsingGroup, "default")
	return ctx
}

func setLastChannelRuleForTest(t *testing.T, ttlSeconds int) {
	t.Helper()
	setting := operation_setting.GetChannelAffinitySetting()
	originalEnabled, originalTTL, originalRules := setting.Enabled, setting.LastChannelTTLSeconds, setting.Rules
	setting.Enabled = true
	setting.LastChannelTTLSeconds = ttlSeconds
	setting.Rules = []operation_setting.ChannelAffinityRule{{
		Name:       "last-channel-test",
		ModelRegex: []string{"^claude-.*$"},
		PathRegex:  []string{"/v1/messages"},
		KeySources: []operation_setting.ChannelAffinityKeySource{{Type: "request_header", Key: "X-Session"}},
	}}
	t.Cleanup(func() {
		setting.Enabled, setting.LastChannelTTLSeconds, setting.Rules = originalEnabled, originalTTL, originalRules
	})
}

func TestLastChannelFallbackSelectsPreviousChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setLastChannelRuleForTest(t, 600)
	const model = "claude-opus-5-5"
	ctx := lastChannelTestContext(t, "fallback-basic", model)

	_, found := GetPreferredChannelByAffinity(ctx, model, "default")
	require.False(t, found, "no rule pin exists yet")

	RecordLastChannel(ctx, model, 26)
	t.Cleanup(func() { ClearLastChannel(ctx, model) })

	channelID, found := GetPreferredChannelByAffinity(ctx, model, "default")
	require.True(t, found)
	require.Equal(t, 26, channelID)

	meta, ok := getChannelAffinityMeta(ctx)
	require.True(t, ok)
	require.True(t, meta.LastChannelFallback)
}

func TestRulePinWinsOverLastChannelFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setLastChannelRuleForTest(t, 600)
	const model = "claude-opus-5-5"
	ctx := lastChannelTestContext(t, "fallback-pin-wins", model)

	_, found := GetPreferredChannelByAffinity(ctx, model, "default")
	require.False(t, found)
	RecordChannelAffinity(ctx, 25)
	RecordLastChannel(ctx, model, 26)
	t.Cleanup(func() {
		ClearCurrentChannelAffinityCache(ctx)
		ClearLastChannel(ctx, model)
	})

	channelID, found := GetPreferredChannelByAffinity(ctx, model, "default")
	require.True(t, found)
	require.Equal(t, 25, channelID)

	meta, ok := getChannelAffinityMeta(ctx)
	require.True(t, ok)
	require.False(t, meta.LastChannelFallback)
}

func TestLastChannelFallbackNeedsMatchingRule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setLastChannelRuleForTest(t, 600)
	ctx := lastChannelTestContext(t, "fallback-no-rule", "gpt-5")

	RecordLastChannel(ctx, "gpt-5", 26)
	t.Cleanup(func() { ClearLastChannel(ctx, "gpt-5") })

	_, found := GetPreferredChannelByAffinity(ctx, "gpt-5", "default")
	require.False(t, found, "a model no rule covers keeps the weighted selection")
}

func TestLastChannelFallbackDisabledByZeroTTL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setLastChannelRuleForTest(t, 0)
	const model = "claude-opus-5-5"
	ctx := lastChannelTestContext(t, "fallback-disabled", model)

	RecordLastChannel(ctx, model, 26)
	t.Cleanup(func() { ClearLastChannel(ctx, model) })

	_, found := GetPreferredChannelByAffinity(ctx, model, "default")
	require.False(t, found)
}

func TestLastChannelFallbackNeedsToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setLastChannelRuleForTest(t, 600)
	const model = "claude-opus-5-5"
	ctx := lastChannelTestContext(t, "fallback-no-token", model)
	ctx.Set(string(constant.ContextKeyTokenId), 0)

	RecordLastChannel(ctx, model, 26)

	_, found := GetPreferredChannelByAffinity(ctx, model, "default")
	require.False(t, found, "a request without a token id is never bound")
}

func TestClearChannelAffinityCacheAllDropsLastChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setLastChannelRuleForTest(t, 600)
	const model = "claude-opus-5-5"
	ctx := lastChannelTestContext(t, "fallback-clear-all", model)

	_, found := GetPreferredChannelByAffinity(ctx, model, "default")
	require.False(t, found, "no rule pin exists yet")
	RecordLastChannel(ctx, model, 26)
	ClearChannelAffinityCacheAll()

	_, found = GetPreferredChannelByAffinity(ctx, model, "default")
	require.False(t, found)
}
