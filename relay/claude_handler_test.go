package relay

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Each attempt builds its outbound body from a copy, so a retry still sees the
// client's request. Pass-through sends the received bytes and skips the deep
// copy; both record the build time once.
func TestClaudeHelperKeepsTheClientRequestAcrossAttempts(t *testing.T) {
	service.InitHttpClient()
	const body = `{"model":"client-model","max_tokens":16,"system":"be brief","messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`
	for _, passThrough := range []bool{false, true} {
		name := "converted"
		if passThrough {
			name = "pass-through"
		}
		t.Run(name, func(t *testing.T) {
			received := make(chan []byte, 2)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				payload, err := io.ReadAll(r.Body)
				if err == nil {
					received <- payload
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"fixture upstream failure"}}`)
			}))
			t.Cleanup(upstream.Close)

			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeAnthropic)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
			common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{
				PassThroughBodyEnabled: passThrough,
				SystemPrompt:           "channel prompt",
				SystemPromptOverride:   true,
			})
			c.Set("model_mapping", `{"client-model":"upstream-model"}`)
			request, err := helper.GetAndValidateClaudeRequest(c)
			require.NoError(t, err)
			info := relaycommon.GenRelayInfoClaude(c, request)
			info.OriginModelName = "client-model"

			for attempt := 0; attempt < 2; attempt++ {
				apiErr := ClaudeHelper(c, info)
				require.NotNil(t, apiErr)
				require.Len(t, received, 1)
				sent := <-received
				if passThrough {
					assert.JSONEq(t, body, string(sent))
				} else {
					assert.Equal(t, "upstream-model", gjson.GetBytes(sent, "model").String())
					assert.Equal(t, "channel prompt\nbe brief", gjson.GetBytes(sent, "system").String())
				}
				assert.Equal(t, "be brief", request.System, "attempt %d left the client's system prompt", attempt)
				assert.Len(t, request.Messages, 1)
			}

			other := service.GenerateTextOtherInfo(c, info, 1, 1, 1, 0, 0, 0, 1)
			adminInfo, ok := other.Snapshot()["admin_info"].(map[string]any)
			require.True(t, ok)
			assert.Contains(t, adminInfo, "outbound_build_ms")
		})
	}
}

// A streamed Claude Code request on an Anthropic channel that really keeps a
// 1-hour cache, whose estimated prompt reaches the threshold, leaves with
// 1-hour breakpoints and the extended cache ttl beta. A shorter prompt, a
// non-stream request (an auto mode check) and a request whose client chose a
// ttl leave as sent.
func TestClaudeHelperDefaultsStreamedBreakpointsToOneHour(t *testing.T) {
	service.InitHttpClient()
	const withoutTTL = `{"model":"claude-opus-5-5","max_tokens":16,"stream":%s,` +
		`"system":[{"type":"text","text":"You are Claude Code.","cache_control":{"type":"ephemeral"%s}}],` +
		`"messages":[{"role":"user","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral"%s}}]}]}`
	cases := []struct {
		name      string
		stream    string
		clientTTL string
		estimate  int
		ttlHeader string
		wantTTL   string
		wantBeta  bool
		wantLog   string
	}{
		{name: "streamed at the threshold", stream: "true", estimate: 200000, wantTTL: "1h", wantBeta: true, wantLog: "1h"},
		{name: "streamed below the threshold", stream: "true", estimate: 199999},
		{name: "non-stream", stream: "false", estimate: 300000},
		{name: "client chose 5m", stream: "true", estimate: 300000, clientTTL: `,"ttl":"5m"`, wantTTL: "5m"},
		{name: "client header keeps 5m", stream: "true", estimate: 300000, ttlHeader: " 5m ", wantLog: "client_5m"},
		{name: "client header other value", stream: "true", estimate: 300000, ttlHeader: "1h", wantTTL: "1h", wantBeta: true, wantLog: "1h"},
		{name: "client header with a body ttl", stream: "true", estimate: 300000, clientTTL: `,"ttl":"1h"`, ttlHeader: "5m", wantTTL: "1h"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			type outbound struct {
				body      []byte
				beta      string
				ttlHeader string
			}
			received := make(chan outbound, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				payload, err := io.ReadAll(r.Body)
				if err == nil {
					received <- outbound{body: payload, beta: r.Header.Get("anthropic-beta"), ttlHeader: r.Header.Get(relaycommon.ClientCacheTTLHeader)}
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"fixture upstream failure"}}`)
			}))
			t.Cleanup(upstream.Close)

			body := fmt.Sprintf(withoutTTL, tc.stream, tc.clientTTL, "")
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Request.Header.Set("anthropic-beta", "claude-code-20250219")
			if tc.ttlHeader != "" {
				c.Request.Header.Set(relaycommon.ClientCacheTTLHeader, tc.ttlHeader)
			}
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeAnthropic)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
			common.SetContextKey(c, constant.ContextKeyChannelOtherSetting, dto.ChannelOtherSettings{PromptCacheTTL1h: true})
			request, err := helper.GetAndValidateClaudeRequest(c)
			require.NoError(t, err)
			info := relaycommon.GenRelayInfoClaude(c, request)
			info.SetEstimatePromptTokens(tc.estimate)

			require.NotNil(t, ClaudeHelper(c, info))
			sent := <-received
			assert.Equal(t, tc.wantTTL, gjson.GetBytes(sent.body, "system.0.cache_control.ttl").String())
			if tc.clientTTL == "" {
				assert.Equal(t, tc.wantTTL, gjson.GetBytes(sent.body, "messages.0.content.0.cache_control.ttl").String())
			} else {
				assert.False(t, gjson.GetBytes(sent.body, "messages.0.content.0.cache_control.ttl").Exists())
			}
			if tc.wantBeta {
				assert.Equal(t, "claude-code-20250219,"+relaycommon.ExtendedCacheTTLBeta, sent.beta)
			} else {
				assert.Equal(t, "claude-code-20250219", sent.beta)
			}
			assert.Equal(t, tc.wantLog, c.GetString(service.DefaultCacheTTLLogKey))
			assert.Empty(t, sent.ttlHeader)
		})
	}
}

// Only a channel marked as really keeping a 1-hour cache gets one. Every
// other Anthropic channel is left at 5 minutes, and a client that asked for
// an hour there is lowered to the duration the upstream gives, so the write
// is not billed by the hour for a five-minute entry.
func TestClaudeHelperKeepsOtherChannelsAtFiveMinutes(t *testing.T) {
	service.InitHttpClient()
	settings := model_setting.GetClaudeSettings()
	savedTTL := settings.DefaultPromptCacheTTL
	t.Cleanup(func() { settings.DefaultPromptCacheTTL = savedTTL })

	const body = `{"model":"claude-opus-5-5","max_tokens":16,"stream":%s,` +
		`"system":[{"type":"text","text":"You are Claude Code.","cache_control":{"type":"ephemeral"%s}}],` +
		`"messages":[{"role":"user","content":"hi"}]}`
	for _, tc := range []struct {
		name      string
		oneHour   bool
		option    string
		stream    string
		clientTTL string
		wantTTL   string
		wantBeta  bool
		wantLog   string
	}{
		{name: "bare breakpoints keep their bytes", stream: "true", wantLog: ""},
		{name: "the client's hour is lowered", stream: "true", clientTTL: `,"ttl":"1h"`, wantTTL: "5m", wantLog: "pinned_5m"},
		{name: "the client's five minutes stay", stream: "true", clientTTL: `,"ttl":"5m"`, wantTTL: "5m", wantLog: ""},
		{name: "a non-stream hour is lowered too", stream: "false", clientTTL: `,"ttl":"1h"`, wantTTL: "5m", wantLog: "pinned_5m"},
		{name: "a 1h channel keeps the client's hour", oneHour: true, stream: "true", clientTTL: `,"ttl":"1h"`, wantTTL: "1h", wantLog: ""},
		{name: "a 1h channel fills bare breakpoints", oneHour: true, stream: "true", wantTTL: "1h", wantBeta: true, wantLog: "1h"},
		{name: "the option off leaves the hour", option: "off", stream: "true", clientTTL: `,"ttl":"1h"`, wantTTL: "1h", wantLog: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			settings.DefaultPromptCacheTTL = "1h"
			if tc.option != "" {
				settings.DefaultPromptCacheTTL = tc.option
			}
			type outbound struct {
				ttl  string
				beta string
			}
			received := make(chan outbound, 1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				payload, err := io.ReadAll(r.Body)
				if err == nil {
					received <- outbound{ttl: gjson.GetBytes(payload, "system.0.cache_control.ttl").String(), beta: r.Header.Get("anthropic-beta")}
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"fixture upstream failure"}}`)
			}))
			t.Cleanup(upstream.Close)

			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(fmt.Sprintf(body, tc.stream, tc.clientTTL)))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Request.Header.Set("anthropic-beta", "claude-code-20250219")
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeAnthropic)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
			common.SetContextKey(c, constant.ContextKeyChannelOtherSetting, dto.ChannelOtherSettings{PromptCacheTTL1h: tc.oneHour})
			request, err := helper.GetAndValidateClaudeRequest(c)
			require.NoError(t, err)
			info := relaycommon.GenRelayInfoClaude(c, request)
			info.SetEstimatePromptTokens(250000)

			require.NotNil(t, ClaudeHelper(c, info))
			sent := <-received
			assert.Equal(t, tc.wantTTL, sent.ttl)
			assert.Equal(t, tc.wantBeta, strings.Contains(sent.beta, relaycommon.ExtendedCacheTTLBeta),
				"the extended cache ttl beta is only for a breakpoint the relay set to an hour")
			assert.Equal(t, tc.wantLog, c.GetString(service.DefaultCacheTTLLogKey))
		})
	}
}

// A retry on the same request context decides the beta afresh, and the two
// options switch the rule: "off" sends the body as the client did, and a 0
// threshold covers every streamed request, even one with no estimate.
func TestClaudeHelperDefaultCacheTTLFollowsEachAttemptAndTheOptions(t *testing.T) {
	service.InitHttpClient()
	settings := model_setting.GetClaudeSettings()
	savedTTL, savedMin := settings.DefaultPromptCacheTTL, settings.DefaultPromptCacheTTLMinTokens
	t.Cleanup(func() {
		settings.DefaultPromptCacheTTL, settings.DefaultPromptCacheTTLMinTokens = savedTTL, savedMin
	})

	type outbound struct {
		ttl  string
		beta string
	}
	received := make(chan outbound, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload, err := io.ReadAll(r.Body)
		if err == nil {
			received <- outbound{ttl: gjson.GetBytes(payload, "system.0.cache_control.ttl").String(), beta: r.Header.Get("anthropic-beta")}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"fixture upstream failure"}}`)
	}))
	t.Cleanup(upstream.Close)

	const body = `{"model":"claude-opus-5-5","max_tokens":16,"stream":true,` +
		`"system":[{"type":"text","text":"You are Claude Code.","cache_control":{"type":"ephemeral"}}],` +
		`"messages":[{"role":"user","content":"hi"}]}`
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeAnthropic)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
	common.SetContextKey(c, constant.ContextKeyChannelOtherSetting, dto.ChannelOtherSettings{PromptCacheTTL1h: true})
	request, err := helper.GetAndValidateClaudeRequest(c)
	require.NoError(t, err)
	info := relaycommon.GenRelayInfoClaude(c, request)

	attempts := []struct {
		name     string
		ttl      string
		min      int
		estimate int
		wantTTL  string
	}{
		{name: "rewritten", ttl: "1h", min: 200000, estimate: 250000, wantTTL: "1h"},
		{name: "retry below the threshold", ttl: "1h", min: 200000, estimate: 1000},
		{name: "option off", ttl: "off", min: 0, estimate: 250000},
		{name: "threshold 0 without an estimate", ttl: "1h", min: 0, estimate: 0, wantTTL: "1h"},
	}
	for _, attempt := range attempts {
		settings.DefaultPromptCacheTTL, settings.DefaultPromptCacheTTLMinTokens = attempt.ttl, attempt.min
		info.SetEstimatePromptTokens(attempt.estimate)
		require.NotNil(t, ClaudeHelper(c, info), attempt.name)
		sent := <-received
		assert.Equal(t, attempt.wantTTL, sent.ttl, attempt.name)
		assert.Equal(t, attempt.wantTTL != "", strings.Contains(sent.beta, relaycommon.ExtendedCacheTTLBeta), attempt.name)
	}
}

// When the upstream answers a rewritten request with a 400 about
// cache_control, the client's own body goes out once more without the beta,
// and the log records the rejection. Any other 400 is returned as it came,
// after one upstream call.
func TestClaudeHelperResendsTheClientBodyWhenTheDefaultTTLIsRejected(t *testing.T) {
	service.InitHttpClient()
	const rejection = `{"type":"error","error":{"type":"invalid_request_error","message":"Claude upstream request failed with status 400: system.0.cache_control.ttl: Input should be '5m' or '1h'"}}`
	const unrelated = `{"type":"error","error":{"type":"invalid_request_error","message":"messages.1.content.0: Invalid signature in thinking block"}}`
	for _, tc := range []struct {
		name       string
		firstReply string
		wantCalls  int
		wantLog    string
		wantError  string
	}{
		{name: "cache ttl rejected", firstReply: rejection, wantCalls: 2, wantLog: "rejected", wantError: "fixture upstream failure"},
		{name: "unrelated 400", firstReply: unrelated, wantCalls: 1, wantLog: "1h", wantError: "Invalid signature"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type outbound struct {
				ttl  string
				beta string
			}
			received := make(chan outbound, 3)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				payload, _ := io.ReadAll(r.Body)
				received <- outbound{ttl: gjson.GetBytes(payload, "system.0.cache_control.ttl").String(), beta: r.Header.Get("anthropic-beta")}
				w.Header().Set("Content-Type", "application/json")
				if len(received) == 1 {
					w.WriteHeader(http.StatusBadRequest)
					_, _ = io.WriteString(w, tc.firstReply)
					return
				}
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"fixture upstream failure"}}`)
			}))
			t.Cleanup(upstream.Close)

			const body = `{"model":"claude-opus-5-5","max_tokens":16,"stream":true,` +
				`"system":[{"type":"text","text":"You are Claude Code.","cache_control":{"type":"ephemeral"}}],` +
				`"messages":[{"role":"user","content":"hi"}]}`
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Request.Header.Set("anthropic-beta", "claude-code-20250219")
			common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeAnthropic)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
			common.SetContextKey(c, constant.ContextKeyChannelOtherSetting, dto.ChannelOtherSettings{PromptCacheTTL1h: true})
			request, err := helper.GetAndValidateClaudeRequest(c)
			require.NoError(t, err)
			info := relaycommon.GenRelayInfoClaude(c, request)
			info.SetEstimatePromptTokens(250000)

			apiErr := ClaudeHelper(c, info)
			require.NotNil(t, apiErr)
			assert.Contains(t, apiErr.Error(), tc.wantError)
			require.Len(t, received, tc.wantCalls)
			first := <-received
			assert.Equal(t, "1h", first.ttl)
			assert.Contains(t, first.beta, relaycommon.ExtendedCacheTTLBeta)
			if tc.wantCalls == 2 {
				second := <-received
				assert.Empty(t, second.ttl, "the resend carries the client's breakpoints")
				assert.Equal(t, "claude-code-20250219", second.beta)
			}
			assert.Equal(t, tc.wantLog, c.GetString(service.DefaultCacheTTLLogKey))
		})
	}
}

// An upstream that cannot verify a thinking block the history replays gets the
// body once more without any thinking block, on the same channel, whatever
// status it used. The conversation's next turn goes without them from the
// start. Another error, or a history with no thinking block, is not resent.
func TestClaudeHelperResendsWithoutThinkingWhenASignatureIsRejected(t *testing.T) {
	service.InitHttpClient()
	require.NoError(t, i18n.Init(), "an unrecovered rejection carries the translated hint")
	const rejection = `{"type":"error","error":{"type":"api_error","message":"status_code=500, messages.1.content.0: Invalid ` + "`signature`" + ` in ` + "`thinking`" + ` block (request id: x)"}}`
	const unrelated = `{"type":"error","error":{"type":"api_error","message":"overloaded"}}`
	history := func(signature string) string {
		return `{"model":"claude-fable-5-2","max_tokens":16,"messages":[` +
			`{"role":"user","content":"hi"},` +
			`{"role":"assistant","content":[{"type":"thinking","thinking":"","signature":"` + signature + `"},{"type":"text","text":"ok"}]},` +
			`{"role":"user","content":"again"}]}`
	}
	for _, tc := range []struct {
		name        string
		passThrough bool
		body        string
		firstReply  string
		firstStatus int
		wantCalls   int
		wantLog     string
	}{
		{name: "converted 500", body: history("sig-converted"), firstReply: rejection, firstStatus: http.StatusInternalServerError, wantCalls: 2, wantLog: "stripped"},
		{name: "pass-through 400", passThrough: true, body: history("sig-pass"), firstReply: rejection, firstStatus: http.StatusBadRequest, wantCalls: 2, wantLog: "stripped"},
		{name: "unrelated error", body: history("sig-unrelated"), firstReply: unrelated, firstStatus: http.StatusInternalServerError, wantCalls: 1},
		{name: "rejection inside the turn in progress", body: history("sig-live"), firstReply: strings.Replace(rejection, "messages.1.", "messages.2.", 1), firstStatus: http.StatusInternalServerError, wantCalls: 1},
		{name: "no thinking in history", body: `{"model":"claude-fable-5-2","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`, firstReply: rejection, firstStatus: http.StatusInternalServerError, wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			received := make(chan []byte, 4)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				payload, _ := io.ReadAll(r.Body)
				received <- payload
				w.Header().Set("Content-Type", "application/json")
				if strings.Contains(string(payload), `"thinking"`) {
					w.WriteHeader(tc.firstStatus)
					_, _ = io.WriteString(w, tc.firstReply)
					return
				}
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"fixture upstream failure"}}`)
			}))
			t.Cleanup(upstream.Close)

			turn := func() *gin.Context {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(tc.body))
				c.Request.Header.Set("Content-Type", "application/json")
				common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeAnthropic)
				common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
				common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{PassThroughBodyEnabled: tc.passThrough})
				c.Set(string(constant.ContextKeyTokenId), 7)
				request, err := helper.GetAndValidateClaudeRequest(c)
				require.NoError(t, err)
				info := relaycommon.GenRelayInfoClaude(c, request)
				require.NotNil(t, ClaudeHelper(c, info))
				return c
			}

			c := turn()
			require.Len(t, received, tc.wantCalls)
			first := <-received
			assert.JSONEq(t, tc.body, string(first), "the first attempt sends the history as received")
			assert.Equal(t, tc.wantLog, c.GetString(service.ThinkingSignatureLogKey))
			if tc.wantCalls == 1 {
				return
			}
			second := <-received
			assert.NotContains(t, string(second), "thinking")
			assert.JSONEq(t, `[{"type":"text","text":"ok"}]`, gjson.GetBytes(second, "messages.1.content").Raw)

			c = turn()
			require.Len(t, received, 1, "the next turn is not refused first")
			assert.NotContains(t, string(<-received), "thinking")
			assert.Equal(t, "pre_stripped", c.GetString(service.ThinkingSignatureLogKey))
		})
	}
}
