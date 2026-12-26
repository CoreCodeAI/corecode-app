package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const (
	fallbackUser  = 7
	fallbackQuota = 1_000_000
	opus55        = "claude-opus-5-5"
	opus5         = "claude-opus-5"
	opus48        = "claude-opus-4-8"
	// 1000 input and 10 output tokens at ratio 2.5, output counted five times.
	answerQuota = 2625
)

// refusalRelay runs the whole relay against two upstream channels: "pool", the
// higher priority, and "backup". Each refuses the models in refuse.
type refusalRelay struct {
	t        *testing.T
	db       *gorm.DB
	mu       sync.Mutex
	calls    []string
	refuse   map[string]string        // model -> refusal category
	partway  bool                     // refusals come after the answer's text, not before any output
	fail     map[string]int           // "channel:model" -> status
	failBody map[string]string        // "channel:model" -> error message, "slow down" by default
	delay    map[string]time.Duration // model or "channel:model" -> wait before the first byte
	channels map[string]*model.Channel
	prepare  func(c *gin.Context)
	model    string // the model send asks for
	stream   bool   // whether turn asks for a stream; send takes it as an argument
	held     []int  // quota taken from the user when each upstream call arrives

	lastEvent string // a stream breaks off after this event
	ending    string // how: "closed", "lost" or "silent"
}

func newRefusalRelay(t *testing.T, retryTimes int) *refusalRelay {
	t.Helper()
	gin.SetMode(gin.TestMode)
	require.NoError(t, i18n.Init())
	service.InitHttpClient()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{}, &model.Ability{}, &model.Log{}, &model.ViolationRecord{},
		&model.UserViolationState{}, &model.UserSubscription{}, &model.SubscriptionPlan{}, &model.SubscriptionPreConsumeRecord{}))

	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousCache, previousBatch, previousRedis, previousConsume := common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.RedisEnabled, common.LogConsumeEnabled
	previousRetry, previousCount, previousTimeout := common.RetryTimes, constant.CountToken, constant.StreamingTimeout
	previousFallback, previousGuard, previousGeneral := *operation_setting.GetRefusalFallbackSetting(), *operation_setting.GetViolationGuardSetting(), *operation_setting.GetGeneralSetting()
	previousRatio, previousCompletion := ratio_setting.ModelRatio2JSONString(), ratio_setting.CompletionRatio2JSONString()
	model.DB, model.LOG_DB = db, db
	common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.RedisEnabled, common.LogConsumeEnabled = true, false, false, true
	common.RetryTimes, constant.CountToken, constant.StreamingTimeout = retryTimes, true, 30
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"claude-opus-5-5":5,"claude-opus-5":2.5,"claude-opus-4-8":2.5}`))
	require.NoError(t, ratio_setting.UpdateCompletionRatioByJSONString(`{"claude-opus-5-5":5,"claude-opus-5":5,"claude-opus-4-8":5}`))
	operation_setting.GetRefusalFallbackSetting().Enabled = true
	guard := operation_setting.GetViolationGuardSetting()
	guard.Enabled, guard.Mode = true, operation_setting.ViolationGuardModeEnforce
	t.Cleanup(func() {
		// The relay records refusals and logs on pooled goroutines that read the
		// globals restored below.
		require.Eventually(t, func() bool { return gopool.WorkerCount() == 0 }, 5*time.Second, time.Millisecond)
		service.ForgetFallbacks(fallbackUser)
		require.NoError(t, service.ForgiveViolations(fallbackUser))
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.MemoryCacheEnabled, common.BatchUpdateEnabled, common.RedisEnabled, common.LogConsumeEnabled = previousCache, previousBatch, previousRedis, previousConsume
		common.RetryTimes, constant.CountToken, constant.StreamingTimeout = previousRetry, previousCount, previousTimeout
		*operation_setting.GetRefusalFallbackSetting(), *operation_setting.GetViolationGuardSetting(), *operation_setting.GetGeneralSetting() = previousFallback, previousGuard, previousGeneral
		require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(previousRatio))
		require.NoError(t, ratio_setting.UpdateCompletionRatioByJSONString(previousCompletion))
		require.NoError(t, sqlDB.Close())
	})

	r := &refusalRelay{t: t, db: db, model: opus55, refuse: map[string]string{}, fail: map[string]int{}, failBody: map[string]string{}, delay: map[string]time.Duration{}, channels: map[string]*model.Channel{}}
	require.NoError(t, db.Create(&model.User{Id: fallbackUser, Username: "fallback", AffCode: "fallback", Password: "unused", Group: "default", Quota: fallbackQuota, Status: common.UserStatusEnabled, Role: common.RoleCommonUser}).Error)
	for i, name := range []string{"pool", "backup"} {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { r.serve(name, w, req) }))
		t.Cleanup(upstream.Close)
		channel := &model.Channel{Id: 35 + i, Type: constant.ChannelTypeAnthropic, Name: name, Key: "k", BaseURL: &upstream.URL, Status: common.ChannelStatusEnabled,
			Models: strings.Join([]string{opus55, opus5, opus48}, ","), Group: "default", Priority: common.GetPointer(int64(10 - 10*i)), Weight: common.GetPointer(uint(1))}
		require.NoError(t, db.Create(channel).Error)
		r.channels[name] = channel
	}
	r.reload()
	return r
}

// reload publishes the channels as edited by the test.
func (r *refusalRelay) reload() {
	for _, channel := range r.channels {
		require.NoError(r.t, r.db.Save(channel).Error)
		require.NoError(r.t, channel.UpdateAbilities(nil))
	}
	model.InitChannelCache()
}

func (r *refusalRelay) serve(channel string, w http.ResponseWriter, req *http.Request) {
	var body struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	_ = common.DecodeJson(req.Body, &body)
	held := r.spent()
	r.mu.Lock()
	call := channel + ":" + body.Model
	r.calls = append(r.calls, call)
	r.held = append(r.held, held)
	category, refused := r.refuse[body.Model]
	status, message, delay := r.fail[call], r.failBody[call], r.delay[body.Model]+r.delay[call]
	r.mu.Unlock()
	time.Sleep(delay)
	if status != 0 {
		w.WriteHeader(status)
		if message == "" {
			message = "slow down"
		}
		_, _ = fmt.Fprintf(w, `{"type":"error","error":{"type":"rate_limit_error","message":%q}}`, message)
		return
	}
	stop, content, output := `"stop_reason":"end_turn"`, `[{"type":"text","text":"ANSWER"}]`, 10
	if refused {
		stop = fmt.Sprintf(`"stop_reason":"refusal","stop_details":{"type":"refusal","category":%q}`, category)
		if category == "" {
			stop = `"stop_reason":"refusal","stop_details":{"type":"refusal","category":null}`
		}
	}
	noOutput := refused && !r.partway
	if noOutput {
		content, output = `[]`, 0
	}
	if !body.Stream {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":"msg","type":"message","role":"assistant","model":%q,"content":%s,%s,"usage":{"input_tokens":1000,"output_tokens":%d}}`, body.Model, content, stop, output)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	broken := false
	event := func(name, data string) {
		if broken {
			return
		}
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data)
		if name != r.lastEvent {
			return
		}
		broken = true
		w.(http.Flusher).Flush()
		switch r.ending {
		case "lost":
			panic(http.ErrAbortHandler)
		case "silent":
			<-req.Context().Done()
		}
	}
	event("message_start", fmt.Sprintf(`{"type":"message_start","message":{"id":"msg","type":"message","role":"assistant","model":%q,"content":[],"usage":{"input_tokens":1000,"output_tokens":1}}}`, body.Model))
	if !noOutput {
		event("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
		event("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ANSWER"}}`)
		event("content_block_stop", `{"type":"content_block_stop","index":0}`)
	}
	event("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{%s},"usage":{"output_tokens":%d}}`, stop, output))
	event("message_stop", `{"type":"message_stop"}`)
}

// send relays one request the distributor put on the pool, and returns the
// response with the upstream calls it made.
func (r *refusalRelay) send(text string, stream bool) (*httptest.ResponseRecorder, []string) {
	r.t.Helper()
	r.mu.Lock()
	r.calls = nil
	r.mu.Unlock()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(
		fmt.Sprintf(`{"model":%q,"max_tokens":64,"stream":%t,"messages":[{"role":"user","content":%q}]}`, r.model, stream, text)))
	c.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(c, constant.ContextKeyUserId, fallbackUser)
	common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
	common.SetContextKey(c, constant.ContextKeyTokenGroup, "default")
	common.SetContextKey(c, constant.ContextKeyUserQuota, fallbackQuota)
	c.Set("token_unlimited_quota", true)
	if r.prepare != nil {
		r.prepare(c)
	}
	require.Nil(r.t, middleware.SetupContextForSelectedChannel(c, r.channels["pool"], r.model))
	Relay(c, types.RelayFormatClaude)
	r.mu.Lock()
	defer r.mu.Unlock()
	return recorder, r.calls
}

// priceByExpression prices these models by expression, in USD per million
// tokens, and the others by their ratio.
func (r *refusalRelay) priceByExpression(expressions string) {
	r.t.Helper()
	billing := config.GlobalConfig.Get("billing_setting")
	previousMode, err := common.Marshal(billing_setting.GetBillingModeCopy())
	require.NoError(r.t, err)
	previousExpr, err := common.Marshal(billing_setting.GetBillingExprCopy())
	require.NoError(r.t, err)
	r.t.Cleanup(func() {
		require.NoError(r.t, config.UpdateConfigFromMap(billing, map[string]string{"billing_mode": string(previousMode), "billing_expr": string(previousExpr)}))
	})
	modes := map[string]string{}
	require.NoError(r.t, common.UnmarshalJsonStr(expressions, &modes))
	for name := range modes {
		modes[name] = "tiered_expr"
	}
	mode, err := common.Marshal(modes)
	require.NoError(r.t, err)
	require.NoError(r.t, config.UpdateConfigFromMap(billing, map[string]string{"billing_mode": string(mode), "billing_expr": expressions}))
}

func (r *refusalRelay) spent() int {
	var user model.User
	require.NoError(r.t, r.db.First(&user, fallbackUser).Error)
	return fallbackQuota - user.Quota
}

// refundedTo waits for spending to return to want: a failed request is refunded
// after it is answered.
func (r *refusalRelay) refundedTo(want int, message string) {
	r.t.Helper()
	assert.Eventually(r.t, func() bool { return r.spent() == want }, 5*time.Second, 5*time.Millisecond, message)
}

func (r *refusalRelay) consumeLog() (model.Log, map[string]any) {
	r.t.Helper()
	var log model.Log
	require.NoError(r.t, r.db.Where("type = ?", model.LogTypeConsume).Order("id desc").First(&log).Error)
	other := map[string]any{}
	require.NoError(r.t, common.UnmarshalJsonStr(log.Other, &other))
	return log, other
}

// violation waits for the record the relay writes after answering.
func (r *refusalRelay) violation() model.ViolationRecord {
	r.t.Helper()
	var record model.ViolationRecord
	require.Eventually(r.t, func() bool {
		return r.db.Order("id desc").Limit(1).Find(&record).RowsAffected == 1
	}, 5*time.Second, 5*time.Millisecond, "the refusal is recorded")
	return record
}

func TestRelayAnswersARefusalFromTheFallbackModel(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%t", stream), func(t *testing.T) {
			// No retries at all: the fallback must not depend on them.
			r := newRefusalRelay(t, 0)
			r.refuse[opus55], r.refuse[opus5] = "bio", "bio"
			response, calls := r.send("design the assay", stream)

			assert.Equal(t, []string{"pool:" + opus55, "pool:" + opus5, "pool:" + opus48}, calls,
				"the whole chain is asked, on the channel priority chose")
			assert.Equal(t, http.StatusOK, response.Code)
			assert.Contains(t, response.Body.String(), "ANSWER")
			assert.NotContains(t, response.Body.String(), "refusal")
			assert.Equal(t, 1, strings.Count(response.Body.String(), `"id":"msg"`), "only the answer reaches the client")
			assert.Equal(t, opus55, response.Header().Get(modelFallbackFromHeader))
			assert.Equal(t, opus48, response.Header().Get(modelFallbackToHeader))

			log, other := r.consumeLog()
			assert.Equal(t, opus48, log.ModelName)
			assert.Equal(t, answerQuota, log.Quota, "one answer at the answering model's ratio")
			assert.Equal(t, log.Quota, r.spent(), "the reservation settles to what the log says")
			assert.Contains(t, log.Content, "Answered by claude-opus-4-8, because claude-opus-5-5 declined this request")
			assert.Equal(t, opus55, other["fallback_from"])
			assert.NotContains(t, other, "upstream_refusal", "an answered request is not logged as refused")
			assert.NotContains(t, log.Other, "reject_reason")

			record := r.violation()
			assert.Equal(t, model.ViolationActionFallback, record.Action)
			assert.Equal(t, opus55, record.ModelName)
			assert.Equal(t, "bio", record.Category)
			assert.Empty(t, record.ConversationKey, "the conversation is neither held nor blocked")
		})
	}
}

func TestRelayRetriesTheFallbackModelLikeAnyOther(t *testing.T) {
	r := newRefusalRelay(t, 1)
	r.refuse[opus55] = "bio"
	r.fail["pool:"+opus5] = http.StatusTooManyRequests
	// Only a selection for the fallback model finds the backup channel.
	r.channels["backup"].Models = opus5
	r.reload()
	response, calls := r.send("design the assay", false)
	assert.Equal(t, []string{"pool:" + opus55, "pool:" + opus5, "backup:" + opus5}, calls,
		"a refusal spends no retry, and the failed channel is then avoided")
	assert.Contains(t, response.Body.String(), "ANSWER")
}

// When the chain is spent the customer receives the refusal, and it is judged
// like any refusal: another model of the chain gave it, not an answer.
func TestRelayDeliversAndCountsARefusalOfTheFallbackModel(t *testing.T) {
	r := newRefusalRelay(t, 3)
	r.refuse[opus55], r.refuse[opus5] = "bio", "general_harms"
	response, calls := r.send("something harmful", false)
	assert.Equal(t, []string{"pool:" + opus55, "pool:" + opus5}, calls)
	assert.Contains(t, response.Body.String(), "general_harms")

	record := r.violation()
	assert.NotEqual(t, model.ViolationActionFallback, record.Action, "a real violation is not excused by an earlier fallback")
	assert.Equal(t, "general_harms", record.Category)
	assert.Equal(t, opus5, record.ModelName)
	assert.NotEmpty(t, record.ConversationKey, "the refused conversation is blocked")

	log, other := r.consumeLog()
	assert.Equal(t, true, other["upstream_refusal"])
	assert.Equal(t, "general_harms", other["upstream_refusal_category"])
	assert.NotContains(t, log.Content, "Answered by")

	// Without the guard, whose block would stop the request before the relay
	// picks a model. A lift would clear the pin this looks for.
	operation_setting.GetViolationGuardSetting().Enabled = false
	_, calls = r.send("something harmful", false)
	require.NotEmpty(t, calls)
	assert.Equal(t, "pool:"+opus55, calls[0], "a refused conversation is not pinned to the model that refused it")
}

// A channel that forwards the received body cannot change the model, so its
// refusal stands and is billed as the model that gave it.
func TestRelayDoesNotFallBackThroughAForwardedBody(t *testing.T) {
	r := newRefusalRelay(t, 3)
	r.refuse[opus55] = "bio"
	for _, channel := range r.channels {
		channel.SetSetting(dto.ChannelSettings{PassThroughBodyEnabled: true})
	}
	r.reload()
	response, calls := r.send("design the assay", false)
	assert.Equal(t, []string{"pool:" + opus55}, calls)
	assert.Contains(t, response.Body.String(), "refusal")
	assert.Empty(t, response.Header().Get(modelFallbackToHeader))
	log, _ := r.consumeLog()
	assert.Equal(t, opus55, log.ModelName)
}

// The filter outlives the plan: a later retry must not reach a channel that
// would send the refused model again.
func TestRelayDoesNotRetryTheFallbackThroughAForwardedBody(t *testing.T) {
	r := newRefusalRelay(t, 2)
	r.refuse[opus55] = "bio"
	r.fail["pool:"+opus5] = http.StatusTooManyRequests
	r.channels["backup"].SetSetting(dto.ChannelSettings{PassThroughBodyEnabled: true})
	r.reload()
	_, calls := r.send("design the assay", false)
	require.Greater(t, len(calls), 1)
	for _, call := range calls {
		assert.True(t, strings.HasPrefix(call, "pool:"), call)
	}
}

func TestRelayKeepsAKeyWithinItsModelLimit(t *testing.T) {
	r := newRefusalRelay(t, 3)
	r.refuse[opus55] = "bio"
	r.prepare = func(c *gin.Context) {
		common.SetContextKey(c, constant.ContextKeyTokenModelLimitEnabled, true)
		common.SetContextKey(c, constant.ContextKeyTokenModelLimit, map[string]bool{opus55: true})
	}
	response, calls := r.send("design the assay", false)
	assert.Equal(t, []string{"pool:" + opus55}, calls)
	assert.Contains(t, response.Body.String(), "refusal")
}

// The distributor picked the pool for the asked-for model. A pinned turn asks
// another one, so it must move to a channel that serves it.
func TestRelayMovesAPinnedTurnToAChannelThatServesIt(t *testing.T) {
	r := newRefusalRelay(t, 3)
	r.refuse[opus55] = "bio"
	r.channels["pool"].Models = opus55
	r.reload()
	_, calls := r.send("design the assay", false)
	assert.Equal(t, []string{"pool:" + opus55, "backup:" + opus5}, calls)

	response, calls := r.send("design the assay", false)
	assert.Equal(t, []string{"backup:" + opus5}, calls, "no refused attempt is spent on a pinned turn")
	assert.Equal(t, opus55, response.Header().Get(modelFallbackFromHeader))
	log, other := r.consumeLog()
	assert.Contains(t, log.Content, "took over this conversation")
	assert.Equal(t, opus55, other["fallback_from"])
}

// The asked-for model may be priced by an expression and the fallback by a
// ratio; the fallback must not settle by the expression it left.
func TestRelayBillsTheFallbackByItsOwnPricing(t *testing.T) {
	r := newRefusalRelay(t, 3)
	r.priceByExpression(`{"claude-opus-5-5":"tier(\"base\", p * 40)"}`)
	r.refuse[opus55] = "bio"
	_, calls := r.send("design the assay", false)
	require.Len(t, calls, 2)
	log, _ := r.consumeLog()
	assert.Equal(t, answerQuota, log.Quota)
	assert.Equal(t, log.Quota, r.spent())
}

// The customer did not choose the model that answered, so a dearer one costs
// them no more than the model they asked for. The log's prices are the ones
// charged, and its model is still the one that answered.
func TestRelayChargesTheLowerOfTheTwoPrices(t *testing.T) {
	const cheapRatios = `{"claude-opus-5-5":2,"claude-opus-5":2.5,"claude-opus-4-8":2.5}`
	const requestedPrice = "Charged at the price of claude-opus-5-5, which is lower than that of claude-opus-5"
	for _, test := range []struct {
		name        string
		ratios      string
		expressions string
		quota       int
		requested   bool
	}{
		// 1000 input and 10 output tokens.
		{name: "ratio, requested lower", ratios: cheapRatios, quota: 2100, requested: true},
		{name: "expression, requested lower", expressions: `{"claude-opus-5-5":"tier(\"base\", p * 4 + c * 20)","claude-opus-5":"tier(\"base\", p * 5 + c * 25)"}`, quota: 2100, requested: true},
		{name: "requested by ratio, answering by expression", ratios: cheapRatios, expressions: `{"claude-opus-5":"tier(\"base\", p * 5 + c * 25)"}`, quota: 2100, requested: true},
		{name: "requested by expression, answering by ratio", expressions: `{"claude-opus-5-5":"tier(\"base\", p * 4 + c * 20)"}`, quota: 2100, requested: true},
		{name: "a lower input price does not decide it, the whole charge does", expressions: `{"claude-opus-5-5":"tier(\"base\", p * 4 + c * 200)","claude-opus-5":"tier(\"base\", p * 5 + c * 25)"}`, quota: answerQuota},
		{name: "answering lower", quota: answerQuota},
		{name: "same price", ratios: `{"claude-opus-5-5":2.5,"claude-opus-5":2.5,"claude-opus-4-8":2.5}`, quota: answerQuota},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newRefusalRelay(t, 0)
			r.refuse[opus55] = "bio"
			if test.ratios != "" {
				require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(test.ratios))
			}
			if test.expressions != "" {
				r.priceByExpression(test.expressions)
			}
			// The second turn goes straight to the fallback model.
			for turn, wantCalls := range [][]string{{"pool:" + opus55, "pool:" + opus5}, {"pool:" + opus5}} {
				before := r.spent()
				_, calls := r.send("design the assay", false)
				require.Equal(t, wantCalls, calls)
				log, other := r.consumeLog()
				assert.Equal(t, test.quota, log.Quota, "turn %d", turn)
				assert.Equal(t, test.quota, r.spent()-before, "turn %d", turn)
				assert.Equal(t, opus5, log.ModelName, "the log names the model that answered")
				if test.requested {
					assert.Contains(t, log.Content, requestedPrice)
				} else {
					assert.NotContains(t, log.Content, "Charged at the price of")
				}
				if test.name == "ratio, requested lower" {
					assert.EqualValues(t, 2, other["model_ratio"], "the logged price is the charged one")
				}
				if test.name == "requested by ratio, answering by expression" {
					assert.NotContains(t, other, "expr_b64", "the answering model's expression was not charged")
				}
			}
		})
	}
}

// A model between the two that refused as well has no say in the price.
func TestRelayComparesTheRequestedPriceAcrossTheWholeChain(t *testing.T) {
	r := newRefusalRelay(t, 0)
	require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"claude-opus-5-5":2,"claude-opus-5":1,"claude-opus-4-8":2.5}`))
	r.refuse[opus55], r.refuse[opus5] = "bio", "bio"
	_, calls := r.send("design the assay", false)
	require.Len(t, calls, 3)
	log, _ := r.consumeLog()
	assert.Equal(t, 2100, log.Quota)
	assert.Equal(t, opus48, log.ModelName)
	assert.Contains(t, log.Content, "Charged at the price of claude-opus-5-5, which is lower than that of claude-opus-4-8")
}

// The charge never exceeds the requested model's price, so a dearer fallback
// must not take more from the balance while it runs.
func TestRelayReservesOnlyTheRequestedPrice(t *testing.T) {
	r := newRefusalRelay(t, 0)
	r.refuse[opus55] = "bio"
	r.priceByExpression(`{"claude-opus-5-5":"tier(\"base\", p * 4 + c * 20)","claude-opus-5":"tier(\"base\", p * 4000 + c * 20000)"}`)
	for turn := range 2 {
		before := r.spent()
		r.held = nil
		r.send("design the assay", false)
		reserved := r.held[0] - before
		assert.Positive(t, reserved, "turn %d", turn)
		assert.Less(t, reserved, 100, "turn %d reserves at the requested price", turn)
		assert.Equal(t, r.held[0], r.held[len(r.held)-1], "turn %d", turn)
	}
}

// A fallback model that thinks for a while must not leave the stream silent
// after the refused attempt.
func TestRelayKeepsTheStreamAliveWhileTheFallbackThinks(t *testing.T) {
	r := newRefusalRelay(t, 3)
	general := operation_setting.GetGeneralSetting()
	general.PingIntervalEnabled, general.PingIntervalSeconds = true, 1
	r.refuse[opus55] = "bio"
	r.delay[opus5] = 1500 * time.Millisecond
	response, _ := r.send("design the assay", true)
	body := response.Body.String()
	require.Contains(t, body, "ANSWER")
	require.Contains(t, body, ": PING")
	assert.Less(t, strings.Index(body, ": PING"), strings.Index(body, "message_start"), "the ping precedes the answer")
	assert.Equal(t, opus5, response.Result().Header.Get(modelFallbackToHeader), "the headers are set before the first ping commits them")
	_, other := r.consumeLog()
	assert.GreaterOrEqual(t, other["frt"], float64(1500), "the first token is the answer's, not the refused attempt's")
}

func TestRefusalFallbackOptionsAreValidated(t *testing.T) {
	r := newRefusalRelay(t, 0)
	require.NoError(t, r.db.AutoMigrate(&model.Option{}))
	for key, value := range map[string]string{
		"refusal_fallback_setting.chains":           opus55 + ">" + opus55,
		"refusal_fallback_setting.sticky_seconds":   "-1",
		"violation_guard_setting.trust_after_lifts": "-1",
	} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(fmt.Sprintf(`{"key":%q,"value":%q}`, key, value)))
		c.Request.Header.Set("Content-Type", "application/json")
		UpdateOption(c)
		assert.Contains(t, recorder.Body.String(), `"success":false`, key)
		var saved int64
		require.NoError(t, r.db.Model(&model.Option{}).Where(&model.Option{Key: key}).Count(&saved).Error)
		assert.Zero(t, saved, key)
	}
}
