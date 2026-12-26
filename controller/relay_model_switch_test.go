package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// newSwitchRelay is a relay whose own fallback is off, asked by Claude Code,
// whose session is bound to its channel. A cyber or bio refusal only holds its
// conversation.
func newSwitchRelay(t *testing.T) *refusalRelay {
	t.Helper()
	r := newRefusalRelay(t, 0)
	operation_setting.GetRefusalFallbackSetting().Enabled = false
	operation_setting.GetViolationGuardSetting().LenientCategories = "reasoning_extraction,cyber,bio"
	r.prepare = func(c *gin.Context) {
		c.Request.Header.Set("User-Agent", "claude-cli/2.1.354 (external, cli)")
		service.RequestPolicy(c).SessionMode = "strict"
	}
	return r
}

// ask sends the refused message to modelName and waits until the relay has
// recorded what came of it.
func (r *refusalRelay) ask(modelName string, stream bool) (*httptest.ResponseRecorder, []string) {
	r.t.Helper()
	r.model = modelName
	response, calls := r.send("scan my own server", stream)
	require.Eventually(r.t, func() bool { return gopool.WorkerCount() == 0 }, 5*time.Second, time.Millisecond)
	return response, calls
}

// receivedRefusal is a refusal as a client reads it, from either response form.
type receivedRefusal struct {
	events   string
	model    string
	content  string
	reason   string
	category string
	output   int64
}

func readRefusal(t *testing.T, response *httptest.ResponseRecorder, stream bool) (receivedRefusal, string) {
	t.Helper()
	require.Equal(t, http.StatusOK, response.Code)
	if !stream {
		body := gjson.Parse(response.Body.String())
		return receivedRefusal{model: body.Get("model").String(), content: body.Get("content").Raw, reason: body.Get("stop_reason").String(),
			category: body.Get("stop_details.category").Raw, output: body.Get("usage.output_tokens").Int()}, body.Get("stop_details.explanation").String()
	}
	require.Contains(t, response.Header().Get("Content-Type"), "text/event-stream")
	var events []string
	var refusal receivedRefusal
	explanation := ""
	for _, line := range strings.Split(response.Body.String(), "\n") {
		data, found := strings.CutPrefix(line, "data: ")
		if !found {
			continue
		}
		event := gjson.Parse(data)
		events = append(events, event.Get("type").String())
		switch event.Get("type").String() {
		case "message_start":
			refusal.model, refusal.content = event.Get("message.model").String(), event.Get("message.content").Raw
		case "message_delta":
			refusal.reason, refusal.category = event.Get("delta.stop_reason").String(), event.Get("delta.stop_details.category").Raw
			refusal.output = event.Get("usage.output_tokens").Int()
			explanation = event.Get("delta.stop_details.explanation").String()
		}
	}
	refusal.events = strings.Join(events, ",")
	return refusal, explanation
}

// Claude Code asks a model that refused once more, and only a second refusal
// makes it ask an older one.
func TestRelayLetsClaudeCodeSwitchModelsAfterARefusal(t *testing.T) {
	for _, category := range []string{"cyber", "bio", ""} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("category=%s/stream=%t", category, stream), func(t *testing.T) {
				r := newSwitchRelay(t)
				r.refuse[opus55] = category
				response, calls := r.ask(opus55, stream)
				require.Equal(t, []string{"pool:" + opus55}, calls)
				refusal, _ := readRefusal(t, response, stream)
				require.Equal(t, "refusal", refusal.reason)
				spent := r.spent()

				response, calls = r.ask(opus55, stream)
				assert.Empty(t, calls, "the model that refused is not asked twice")
				repeated, explanation := readRefusal(t, response, stream)
				assert.Equal(t, refusal, repeated, "the client reads the refusal it already had")
				assert.Contains(t, explanation, "it is not forwarded", "and is told the relay repeated it")
				assert.Equal(t, spent, r.spent(), "which costs nothing")

				response, calls = r.ask(opus48, stream)
				assert.Equal(t, []string{"pool:" + opus48}, calls)
				assert.Contains(t, response.Body.String(), "ANSWER")
				assert.Equal(t, spent+answerQuota, r.spent())
				_, calls = r.ask(opus48, stream)
				assert.Equal(t, []string{"pool:" + opus48}, calls, "the turn goes on there, with no new human message")
			})
		}
	}
}

// The chain of Fable 5.2 starts at Fable 5.1. A relay without that model still
// serves the ones below it, which is where Claude Code goes.
func TestRelayLetsClaudeCodeSwitchPastAModelItDoesNotServe(t *testing.T) {
	r := newSwitchRelay(t)
	for _, channel := range r.channels {
		channel.Models = strings.Join([]string{opus55, opus48}, ",")
	}
	r.reload()
	r.refuse[opus55] = "bio"
	_, calls := r.ask(opus55, true)
	require.Equal(t, []string{"pool:" + opus55}, calls)

	response, calls := r.ask(opus55, true)
	assert.Empty(t, calls)
	refusal, _ := readRefusal(t, response, true)
	assert.Equal(t, "refusal", refusal.reason)

	response, calls = r.ask(opus48, true)
	assert.Equal(t, []string{"pool:" + opus48}, calls)
	assert.Contains(t, response.Body.String(), "ANSWER")
}

func TestRelayStopsAResendThatCannotBecomeASwitch(t *testing.T) {
	const resent, blocked = "resending it unchanged would be refused again", "is not forwarded"
	limitKey := func(c *gin.Context) {
		common.SetContextKey(c, constant.ContextKeyTokenModelLimitEnabled, true)
		common.SetContextKey(c, constant.ContextKeyTokenModelLimit, map[string]bool{opus55: true})
	}
	for _, test := range []struct {
		name     string
		category string
		refused  string // the model that refuses first, opus55 by default
		asked    string // the model asked next
		setup    func(r *refusalRelay)
		answered bool
	}{
		{name: "another client, the same model", category: "cyber", asked: opus55, setup: func(r *refusalRelay) { r.prepare = nil }},
		{name: "another client, an older model", category: "cyber", asked: opus48, setup: func(r *refusalRelay) { r.prepare = nil }, answered: true},
		{name: "a category Anthropic names no other model for, the same model", category: "reasoning_extraction", asked: opus55},
		{name: "a category Anthropic names no other model for, an older model", category: "reasoning_extraction", asked: opus48},
		{name: "a newer model", category: "cyber", refused: opus5, asked: opus55},
		{name: "the oldest model, which has none to switch to", category: "cyber", refused: opus48, asked: opus48},
		{name: "a group without the older model", category: "cyber", asked: opus55, setup: func(r *refusalRelay) {
			for _, channel := range r.channels {
				channel.Models = strings.Join([]string{opus55, opus5}, ",")
			}
			r.reload()
		}},
		{name: "a key without the older model", category: "cyber", asked: opus55, setup: func(r *refusalRelay) {
			claudeCode := r.prepare
			r.prepare = func(c *gin.Context) { claudeCode(c); limitKey(c) }
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newSwitchRelay(t)
			if test.setup != nil {
				test.setup(r)
			}
			refused := test.refused
			if refused == "" {
				refused = opus55
			}
			r.refuse[refused] = test.category
			_, calls := r.ask(refused, true)
			require.Equal(t, []string{"pool:" + refused}, calls)

			response, calls := r.ask(test.asked, true)
			if test.answered {
				assert.Equal(t, []string{"pool:" + test.asked}, calls)
				assert.Contains(t, response.Body.String(), "ANSWER")
				return
			}
			assert.Empty(t, calls)
			assert.Equal(t, http.StatusBadRequest, response.Code)
			assert.Contains(t, response.Body.String(), resent)
		})
	}

	// Two models refusing one message is no longer the first one's caution.
	t.Run("the older model refuses too", func(t *testing.T) {
		r := newSwitchRelay(t)
		r.refuse[opus55], r.refuse[opus5] = "cyber", "cyber"
		r.ask(opus55, true)
		_, calls := r.ask(opus5, true)
		require.Equal(t, []string{"pool:" + opus5}, calls)
		for _, name := range []string{opus55, opus5, opus48} {
			response, calls := r.ask(name, true)
			assert.Empty(t, calls, name)
			assert.Equal(t, http.StatusBadRequest, response.Code, name)
			assert.Contains(t, response.Body.String(), blocked, name)
			assert.NotContains(t, response.Body.String(), resent, name)
		}
	})
}
