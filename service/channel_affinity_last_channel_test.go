package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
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

// keylessTestContext is a request on one token whose body is given, for rules
// that read the body.
func keylessTestContext(t *testing.T, tokenID int, body string) *gin.Context {
	t.Helper()
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Set(string(constant.ContextKeyTokenId), tokenID)
	common.SetContextKey(ctx, constant.ContextKeyUsingGroup, "default")
	return ctx
}

func setKeylessRulesForTest(t *testing.T, rules ...operation_setting.ChannelAffinityRule) {
	t.Helper()
	setting := operation_setting.GetChannelAffinitySetting()
	originalEnabled, originalTTL, originalRules := setting.Enabled, setting.LastChannelTTLSeconds, setting.Rules
	setting.Enabled = true
	setting.LastChannelTTLSeconds = 600
	setting.Rules = rules
	t.Cleanup(func() {
		setting.Enabled, setting.LastChannelTTLSeconds, setting.Rules = originalEnabled, originalTTL, originalRules
	})
}

func claudeUserIDRuleForTest(mode string) operation_setting.ChannelAffinityRule {
	return operation_setting.ChannelAffinityRule{
		Name:              "claude cli trace",
		ModelRegex:        []string{"^claude-.*$"},
		PathRegex:         []string{"/v1/messages"},
		KeySources:        []operation_setting.ChannelAffinityKeySource{{Type: "gjson", Path: "metadata.user_id"}},
		SessionMode:       mode,
		IncludeUsingGroup: true,
		IncludeRuleName:   true,
		ParamOverrideTemplate: map[string]any{
			"operations": []any{map[string]any{"mode": "pass_headers"}},
		},
	}
}

// A client that is not Claude Code puts its own id in metadata.user_id. Its
// requests used to take a random channel each; they now stay where the token's
// previous request went, without a pin under that id.
func TestUserIDWithoutSessionKeepsTheTokensChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rule := claudeUserIDRuleForTest("prefer")
	setKeylessRulesForTest(t, rule)
	const model = "claude-opus-5-5"
	tokenID := int(lastChannelTestSeq.Add(1))
	body := `{"model":"claude-opus-5-5","metadata":{"user_id":"customer-162"}}`

	first := keylessTestContext(t, tokenID, body)
	_, found := GetPreferredChannelByAffinity(first, model, "default")
	require.False(t, found, "the token has no previous channel yet")
	RecordChannelAffinity(first, 26)
	RecordLastChannel(first, model, 26)
	t.Cleanup(func() { ClearLastChannel(first, model) })

	second := keylessTestContext(t, tokenID, body)
	channelID, found := GetPreferredChannelByAffinity(second, model, "default")
	require.True(t, found)
	require.Equal(t, 26, channelID)
	meta, ok := getChannelAffinityMeta(second)
	require.True(t, ok)
	require.True(t, meta.LastChannelFallback)
	require.False(t, ShouldSkipRetryAfterChannelAffinityFailure(second))
	_, applied := ApplyChannelAffinityOverrideTemplate(second, map[string]any{})
	require.True(t, applied, "the rule's header template still applies")

	for _, value := range []string{"customer-162", ""} {
		_, stored, err := getChannelAffinityCache().Get(buildChannelAffinityCacheKeySuffix(rule, model, "default", value))
		require.NoError(t, err)
		require.False(t, stored, "no pin is stored under the end-user id or an empty key")
	}

	otherToken := keylessTestContext(t, tokenID+1000000, body)
	_, found = GetPreferredChannelByAffinity(otherToken, model, "default")
	require.False(t, found, "another token with the same user id is not bound")
}

// A body without metadata.user_id gets the same fallback, without the header
// template, which applies only when the rule's key field is present.
func TestMissingKeyKeepsTheTokensChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setKeylessRulesForTest(t, claudeUserIDRuleForTest("prefer"))
	const model = "claude-opus-5-5"
	tokenID := int(lastChannelTestSeq.Add(1))
	body := `{"model":"claude-opus-5-5"}`

	first := keylessTestContext(t, tokenID, body)
	_, found := GetPreferredChannelByAffinity(first, model, "default")
	require.False(t, found)
	RecordLastChannel(first, model, 24)
	t.Cleanup(func() { ClearLastChannel(first, model) })

	second := keylessTestContext(t, tokenID, body)
	channelID, found := GetPreferredChannelByAffinity(second, model, "default")
	require.True(t, found)
	require.Equal(t, 24, channelID)
	_, applied := ApplyChannelAffinityOverrideTemplate(second, map[string]any{})
	require.False(t, applied, "a request the rule cannot key gets no header template")
}

// A strict rule cannot insist on a binding it has no key for.
func TestStrictRuleWithoutKeyPrefersAndRetries(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setKeylessRulesForTest(t, claudeUserIDRuleForTest("strict"))
	const model = "claude-opus-5-5"
	ctx := keylessTestContext(t, int(lastChannelTestSeq.Add(1)), `{"model":"claude-opus-5-5"}`)

	_, found := GetPreferredChannelByAffinity(ctx, model, "default")
	require.False(t, found)
	require.Equal(t, "prefer", RequestPolicy(ctx).SessionMode)
	require.False(t, ShouldSkipRetryAfterChannelAffinityFailure(ctx))
}

// A rule whose session mode is off keeps the weighted selection for requests
// it cannot key, as the Codex rule does.
func TestOffRuleWithoutKeyKeepsWeightedSelection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setKeylessRulesForTest(t, claudeUserIDRuleForTest("off"))
	const model = "claude-opus-5-5"
	tokenID := int(lastChannelTestSeq.Add(1))
	first := keylessTestContext(t, tokenID, `{"model":"claude-opus-5-5"}`)
	_, _ = GetPreferredChannelByAffinity(first, model, "default")
	RecordLastChannel(first, model, 24)
	t.Cleanup(func() { ClearLastChannel(first, model) })

	second := keylessTestContext(t, tokenID, `{"model":"claude-opus-5-5"}`)
	_, found := GetPreferredChannelByAffinity(second, model, "default")
	require.False(t, found)
	_, ok := getChannelAffinityMeta(second)
	require.False(t, ok, "a missing key under an off rule leaves no affinity context")
}

// A later rule that can key the request wins over an earlier one that cannot.
func TestLaterKeyedRuleWinsOverKeylessRule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	headerRule := operation_setting.ChannelAffinityRule{
		Name:       "header session",
		ModelRegex: []string{"^claude-.*$"},
		PathRegex:  []string{"/v1/messages"},
		KeySources: []operation_setting.ChannelAffinityKeySource{{Type: "request_header", Key: "X-Session"}},
	}
	setKeylessRulesForTest(t, claudeUserIDRuleForTest("prefer"), headerRule)
	const model = "claude-opus-5-5"
	tokenID := int(lastChannelTestSeq.Add(1))

	first := keylessTestContext(t, tokenID, `{"model":"claude-opus-5-5"}`)
	first.Request.Header.Set("X-Session", "keyed-later-rule")
	_, found := GetPreferredChannelByAffinity(first, model, "default")
	require.False(t, found)
	RecordChannelAffinity(first, 25)
	RecordLastChannel(first, model, 26)
	t.Cleanup(func() {
		ClearCurrentChannelAffinityCache(first)
		ClearLastChannel(first, model)
	})

	second := keylessTestContext(t, tokenID, `{"model":"claude-opus-5-5"}`)
	second.Request.Header.Set("X-Session", "keyed-later-rule")
	channelID, found := GetPreferredChannelByAffinity(second, model, "default")
	require.True(t, found)
	require.Equal(t, 25, channelID, "the header rule's pin, not the token's last channel")
	meta, ok := getChannelAffinityMeta(second)
	require.True(t, ok)
	require.Equal(t, "header session", meta.RuleName)
}
