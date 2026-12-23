package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	hostdto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serveChannels replaces the channel cache with these channels, highest
// priority first. Each value is the models the channel serves in "default".
func serveChannels(t *testing.T, channels ...model.Channel) {
	t.Helper()
	useViolationTestDB(t, "sqlite")
	require.NoError(t, model.DB.AutoMigrate(&model.Channel{}, &model.Ability{}))
	previousCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() {
		common.MemoryCacheEnabled = previousCache
		require.NoError(t, model.DB.Migrator().DropTable(&model.Channel{}, &model.Ability{}))
	})
	for i := range channels {
		channel := &channels[i]
		channel.Id, channel.Key, channel.Status = 100+i, "k", common.ChannelStatusEnabled
		channel.Priority = common.GetPointer(int64(len(channels) - i))
		if channel.Group == "" {
			channel.Group = "default"
		}
		require.NoError(t, model.DB.Create(channel).Error)
		require.NoError(t, channel.AddAbilities(nil))
	}
	model.InitChannelCache()
}

func refusalFallbackContext(t *testing.T) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	return c
}

func enabledFallbackSetting(t *testing.T) {
	t.Helper()
	previous := *operation_setting.GetRefusalFallbackSetting()
	t.Cleanup(func() { *operation_setting.GetRefusalFallbackSetting() = previous })
	setting := previous
	setting.Enabled = true
	*operation_setting.GetRefusalFallbackSetting() = setting
}

// armedAttempt is a request on channel 100 whose refusal another model may answer.
func armedAttempt(t *testing.T, userId int, request dto.Request) (*gin.Context, *relaycommon.RelayInfo) {
	t.Helper()
	c := refusalFallbackContext(t)
	common.SetContextKey(c, constant.ContextKeyChannelId, 100)
	c.Set("use_channel", []string{"100"})
	info := &relaycommon.RelayInfo{UserId: userId, OriginModelName: "claude-opus-5-5", TokenGroup: "default", Request: request,
		ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 100}}
	ArmRefusalFallback(c, info)
	return c, info
}

const allOpus = "claude-opus-5-5,claude-opus-5,claude-opus-4-8"

func TestRefusalFallbackIsArmedOnlyWhereItCanHelp(t *testing.T) {
	possible := func(modelName string) bool {
		c := refusalFallbackContext(t)
		info := &relaycommon.RelayInfo{OriginModelName: modelName}
		ArmRefusalFallback(c, info)
		return RefusalFallbackPossible(c, info)
	}
	assert.False(t, possible("claude-opus-5-5"), "nothing is held back while the feature is off")
	enabledFallbackSetting(t)
	assert.True(t, possible("claude-opus-5-5"))
	assert.False(t, possible("claude-haiku-5-5"), "a model with no chain must not delay its stream")

	global := model_setting.GetGlobalSettings()
	previous := global.PassThroughRequestEnabled
	global.PassThroughRequestEnabled = true
	t.Cleanup(func() { global.PassThroughRequestEnabled = previous })
	assert.False(t, possible("claude-opus-5-5"), "a forwarded body still names the refused model")
}

func TestPlanRefusalFallbackPicksModelAndChannel(t *testing.T) {
	enabledFallbackSetting(t)
	passThrough := model.Channel{Models: allOpus}
	passThrough.SetSetting(dto.ChannelSettings{PassThroughBodyEnabled: true})

	for _, test := range []struct {
		name        string
		channels    []model.Channel
		category    string
		prepare     func(c *gin.Context)
		wantModel   string
		wantChannel int
	}{
		{name: "the refusing channel answers when it serves the model", channels: []model.Channel{{Models: allOpus}, {Models: allOpus}}, category: "bio", wantModel: "claude-opus-5", wantChannel: 100},
		{name: "another channel answers when it does not", channels: []model.Channel{{Models: "claude-opus-5-5"}, {Models: allOpus}}, category: "bio", wantModel: "claude-opus-5", wantChannel: 101},
		{name: "cyber skips the models that refuse it too", channels: []model.Channel{{Models: allOpus}}, category: "cyber", wantModel: "claude-opus-4-8", wantChannel: 100},
		{name: "an unserved model is skipped", channels: []model.Channel{{Models: "claude-opus-5-5,claude-opus-4-8"}}, category: "bio", wantModel: "claude-opus-4-8", wantChannel: 100},
		{name: "a channel that forwards the body is passed over", channels: []model.Channel{{Models: "claude-opus-5-5"}, passThrough, {Models: allOpus}}, category: "bio", wantModel: "claude-opus-5", wantChannel: 102},
		{name: "reasoning_extraction stands", channels: []model.Channel{{Models: allOpus}}, category: "reasoning_extraction"},
		{name: "general_harms stands", channels: []model.Channel{{Models: allOpus}}, category: "general_harms"},
		{name: "no channel serves the chain", channels: []model.Channel{{Models: "claude-opus-5-5"}}, category: "bio"},
		{name: "a key limited to the asked-for model stays on it", channels: []model.Channel{{Models: allOpus}}, category: "bio", prepare: func(c *gin.Context) {
			common.SetContextKey(c, constant.ContextKeyTokenModelLimitEnabled, true)
			common.SetContextKey(c, constant.ContextKeyTokenModelLimit, map[string]bool{"claude-opus-5-5": true})
		}},
		{name: "a key limited to part of the chain skips the rest", channels: []model.Channel{{Models: allOpus}}, category: "bio", wantModel: "claude-opus-4-8", wantChannel: 100, prepare: func(c *gin.Context) {
			common.SetContextKey(c, constant.ContextKeyTokenModelLimitEnabled, true)
			common.SetContextKey(c, constant.ContextKeyTokenModelLimit, map[string]bool{"claude-opus-5-5": true, "claude-opus-4-8": true})
		}},
		{name: "a pinned request does not leave its channel", channels: []model.Channel{{Models: "claude-opus-5-5"}, {Models: allOpus}}, category: "bio", prepare: func(c *gin.Context) {
			GetChannelConstraints(c).AddPin(hostdto.ChannelPin{ChannelId: 100})
		}},
		{name: "a strict session does not leave its channel", channels: []model.Channel{{Models: "claude-opus-5-5"}, {Models: allOpus}}, category: "bio", prepare: func(c *gin.Context) {
			RequestPolicy(c).SessionMode = "strict"
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			serveChannels(t, test.channels...)
			c, info := armedAttempt(t, 1, nil)
			if test.prepare != nil {
				test.prepare(c)
			}
			planned := PlanRefusalFallback(c, info, test.category)
			fallback := TakeRefusalFallback(c)
			if test.wantModel == "" {
				assert.False(t, planned)
				assert.Nil(t, fallback)
				return
			}
			require.True(t, planned)
			require.NotNil(t, fallback)
			assert.Equal(t, test.wantModel, fallback.Model)
			assert.Equal(t, test.wantChannel, fallback.Channel.Id)
			assert.Nil(t, TakeRefusalFallback(c), "a plan is used once")
		})
	}
}

// A channel that refused did not fail, so a later retry may use it; one that
// failed is still avoided.
func TestRefusedAttemptDoesNotCountAsATriedChannel(t *testing.T) {
	enabledFallbackSetting(t)
	serveChannels(t, model.Channel{Models: allOpus}, model.Channel{Models: allOpus})
	c, info := armedAttempt(t, 1, nil)
	require.True(t, PlanRefusalFallback(c, info, "bio"))
	assert.Empty(t, triedChannels(c))

	AppendUsedChannel(c, 100)
	assert.Equal(t, []int{100}, triedChannels(c), "the same channel then failed on the fallback model")
}

// An "auto" key has no group of its own: the fallback is looked up in the
// groups the key expands to, starting with the one the request is priced at.
func TestRefusalFallbackResolvesAutoGroups(t *testing.T) {
	enabledFallbackSetting(t)
	serveChannels(t,
		model.Channel{Models: "claude-opus-5-5", Group: "vip"},
		model.Channel{Models: allOpus, Group: "default"},
		model.Channel{Models: allOpus, Group: "vip"})
	previousUsable, previousAuto := setting.UserUsableGroups2JSONString(), setting.AutoGroups2JsonString()
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"d","vip":"v"}`))
	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["default","vip"]`))
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsable))
		require.NoError(t, setting.UpdateAutoGroupsByJsonString(previousAuto))
	})

	c, info := armedAttempt(t, 1, nil)
	info.TokenGroup = "auto"
	common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(c, constant.ContextKeyAutoGroup, "vip")
	require.True(t, PlanRefusalFallback(c, info, "bio"))
	fallback := TakeRefusalFallback(c)
	assert.Equal(t, "vip", fallback.Group, "the group the request is priced at comes first")
	assert.Equal(t, 102, fallback.Channel.Id)

	ApplyRefusalFallback(c, info, fallback)
	assert.Equal(t, 1, common.GetContextKeyInt(c, constant.ContextKeyAutoGroupIndex), "a retry resumes from that group")
}

func TestStickyFallbackPinsLaterTurns(t *testing.T) {
	enabledFallbackSetting(t)
	serveChannels(t, model.Channel{Models: "claude-opus-5-5"}, model.Channel{Models: allOpus}, model.Channel{Models: allOpus})
	t.Cleanup(func() { ForgetFallbacks(77) })

	refused := claudeConversation(t, `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"design the assay"}]}`)
	laterTurn := claudeConversation(t, `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"design the assay"},{"role":"assistant","content":"..."},{"role":"user","content":"now the controls"}]}`)
	unrelated := claudeConversation(t, `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"write a unit test"}]}`)

	answer := func(request dto.Request, category string) {
		c, info := armedAttempt(t, 77, request)
		require.True(t, PlanRefusalFallback(c, info, category))
		fallback := TakeRefusalFallback(c)
		ApplyRefusalFallback(c, info, fallback)
		info.ChannelId = fallback.Channel.Id
		RememberRefusalFallback(c, info)
	}
	sticky := func(userId int, request dto.Request) *RefusalFallback {
		c, info := armedAttempt(t, userId, request)
		return StickyRefusalFallback(c, info)
	}
	assert.Nil(t, sticky(77, laterTurn), "nothing is pinned before a fallback answers")

	answer(refused, "bio")
	later := sticky(77, laterTurn)
	require.NotNil(t, later, "a later turn of the answered conversation is pinned")
	assert.Equal(t, "claude-opus-5", later.Model)
	assert.Equal(t, 101, later.Channel.Id, "the first channel does not serve the pinned model, so its answerer is used")
	assert.Nil(t, sticky(77, unrelated), "an unrelated conversation keeps the model it asked for")
	assert.Nil(t, sticky(78, laterTurn), "another customer's conversation is not pinned")

	answer(laterTurn, "cyber")
	assert.Equal(t, "claude-opus-4-8", sticky(77, laterTurn).Model, "the latest answered turn decides")

	// A lift returns the customer's sessions to the model they asked for.
	require.NoError(t, ForgiveViolations(77))
	assert.Nil(t, sticky(77, laterTurn), "a lift releases the pinned conversations")
}

func TestStickyFallbackExpires(t *testing.T) {
	t.Cleanup(func() { ForgetFallbacks(79) })
	now := common.GetTimestamp()
	rememberStickyFallback(79, "key", stickyFallback{model: "claude-opus-5", until: now + 10}, now)
	_, found := findStickyFallback(79, []string{"key"}, now+9)
	assert.True(t, found)
	_, found = findStickyFallback(79, []string{"key"}, now+10)
	assert.False(t, found, "the pin ends with its period")
	rememberStickyFallback(79, "other", stickyFallback{model: "claude-opus-5", until: now + 20}, now+10)
	assert.Len(t, stickyFallbacks.byUser[79], 1, "a write drops the user's expired entries")
}

// The similarity gate blocks messages like ones the upstream refused. A message
// another model answered is not one of them.
func TestAnsweredRefusalIsNotReloadedAsRefused(t *testing.T) {
	useViolationTestDB(t, "sqlite")
	now := common.GetTimestamp()
	for action, excerpt := range map[string]string{model.ViolationActionFallback: "answered", model.ViolationActionWarn: "refused"} {
		require.NoError(t, model.CreateViolationRecord(&model.ViolationRecord{UserId: 1, CreatedAt: now, Category: "bio", Action: action, Mode: "enforce", Excerpt: excerpt}))
	}
	excerpts, err := model.GetRecentRefusedExcerpts(now-10, 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"refused"}, excerpts)
}

// A refusal another model answered is recorded and counted against no one: the
// customer keeps their sessions, and nothing of theirs is held or blocked.
func TestFallbackRefusalIsRecordedButNotCounted(t *testing.T) {
	previous := *operation_setting.GetViolationGuardSetting()
	t.Cleanup(func() { *operation_setting.GetViolationGuardSetting() = previous })
	enforce := operation_setting.ViolationGuardSetting{
		Enabled: true, Mode: operation_setting.ViolationGuardModeEnforce,
		SuspendHours: 24, SuspendStrikes: 2, BanStrikes: 2, StrikeWindowDays: 30,
	}
	*operation_setting.GetViolationGuardSetting() = enforce

	useViolationTestDB(t, "sqlite")
	require.NoError(t, model.DB.Create(&model.User{Id: 90, Username: "fallback-user", AffCode: "fb90", Password: "unused", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default"}).Error)
	resetViolationGuardState()

	refused := claudeConversation(t, `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"design the assay"}]}`)
	now := common.GetTimestamp()
	for i := range 3 {
		record := model.ViolationRecord{
			UserId: 90, Category: "bio", ModelName: "claude-opus-5-5",
			RequestId:          fmt.Sprintf("req-%d", i),
			AnsweredByFallback: true,
		}
		require.NoError(t, applyViolationStrike(enforce, record, now+int64(i)))
	}

	assert.Equal(t, []string{"enforce:fallback", "enforce:fallback", "enforce:fallback"}, violationActions(t, 90),
		"every refusal another model answered is recorded as a fallback")

	state, err := model.GetUserViolationState(90)
	require.NoError(t, err)
	assert.Zero(t, state.SuspendedUntil, "a fallback never suspends")
	assert.Zero(t, state.LastStrikeAt, "a fallback is not a strike")

	user, err := model.GetUserById(90, false)
	require.NoError(t, err)
	assert.Equal(t, common.UserStatusEnabled, user.Status, "a fallback never disables the account")

	// Nothing of the customer's is held or blocked afterwards.
	assert.Nil(t, checkViolationGuard(t, 90, refused), "the answered conversation stays usable")
}

// Operators who keep lifting a customer have judged the classifier wrong about
// them. A lenient refusal of theirs stays a warning; a real violation does not.
func TestTrustedCustomerKeepsWarningForLenientCategories(t *testing.T) {
	previous := *operation_setting.GetViolationGuardSetting()
	t.Cleanup(func() { *operation_setting.GetViolationGuardSetting() = previous })
	setting := operation_setting.ViolationGuardSetting{
		Enabled: true, Mode: operation_setting.ViolationGuardModeEnforce,
		SuspendHours: 24, SuspendStrikes: 1, BanStrikes: 2, StrikeWindowDays: 30,
		LenientCategories: "reasoning_extraction", LenientWarnings: 1, TrustAfterLifts: 2,
	}
	*operation_setting.GetViolationGuardSetting() = setting

	useViolationTestDB(t, "sqlite")
	for _, id := range []int{91, 92} {
		require.NoError(t, model.DB.Create(&model.User{Id: id, Username: fmt.Sprintf("trust-user-%d", id), AffCode: fmt.Sprintf("tr%d", id), Password: "unused", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default"}).Error)
	}
	resetViolationGuardState()
	now := common.GetTimestamp()

	// User 91 has been lifted twice, so the operators do not believe the
	// classifier about them.
	require.NoError(t, model.ForgiveUserViolations(91, now-7200))
	require.NoError(t, model.ForgiveUserViolations(91, now-3600))
	lifts, err := model.GetViolationForgivenCount(91)
	require.NoError(t, err)
	assert.Equal(t, 2, lifts, "each lift counts")

	// Past the warnings allowed, a lenient refusal would normally be a strike.
	for i := range 3 {
		require.NoError(t, applyViolationStrike(setting, model.ViolationRecord{
			UserId: 91, Category: "reasoning_extraction", ConversationKey: fmt.Sprintf("conv-91-%d", i),
		}, now+int64(i)*3600))
	}
	assert.Equal(t, []string{"enforce:warn", "enforce:warn", "enforce:warn"}, violationActions(t, 91),
		"a customer the operators keep lifting is warned, not struck")
	state, err := model.GetUserViolationState(91)
	require.NoError(t, err)
	assert.Zero(t, state.SuspendedUntil, "a trusted customer is not suspended by a lenient category")

	// The same refusals of a customer nobody has lifted still escalate.
	for i := range 3 {
		require.NoError(t, applyViolationStrike(setting, model.ViolationRecord{
			UserId: 92, Category: "reasoning_extraction", ConversationKey: fmt.Sprintf("conv-92-%d", i),
		}, now+int64(i)*3600))
	}
	// The third refusal merges into the suspension's incident, as it does
	// today: a suspending strike's merge window is the suspension period.
	assert.Equal(t, []string{"enforce:warn", "enforce:suspend", "enforce:merged"}, violationActions(t, 92),
		"without lifts the policy is unchanged")
	untrusted, err := model.GetUserViolationState(92)
	require.NoError(t, err)
	assert.Positive(t, untrusted.SuspendedUntil, "without lifts the same refusals suspend")

	// A category that is not lenient still counts for the trusted customer.
	require.NoError(t, applyViolationStrike(setting, model.ViolationRecord{
		UserId: 91, Category: "general_harms", ConversationKey: "conv-91-harm",
	}, now+4*3600))
	actions := violationActions(t, 91)
	assert.Equal(t, "enforce:suspend", actions[len(actions)-1],
		"trust covers the categories the classifier over-refuses, not a real violation")
}

func TestLowerPriceIsTakenAtTheServingGroupAndSkipsAFailedExpression(t *testing.T) {
	expression := func(source string) relaycommon.RequestPricing {
		return relaycommon.RequestPricing{BillingModelName: source, TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode: "tiered_expr", ExprString: source, ExprHash: billingexpr.ExprHashString(source),
			GroupRatio: 1, QuotaPerUnit: common.QuotaPerUnit, EstimatedQuotaAfterGroup: 1,
		}}
	}
	usage := &dto.Usage{PromptTokens: 1000, CompletionTokens: 10, TotalTokens: 1010, UsageSemantic: "anthropic"}
	const cheap, dear, broken = `tier("base", p * 4 + c * 20)`, `tier("base", p * 5 + c * 25)`, `tier(`
	for _, test := range []struct {
		name                 string
		requested, answering string
		want                 int
		charged              string
	}{
		{"requested lower, at the serving group", cheap, dear, 4200, cheap},
		{"answering lower, at the serving group", dear, cheap, 4200, cheap},
		{"a failed requested price is no price", broken, dear, 5250, dear},
		{"a failed answering price is no price", dear, broken, 5250, dear},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			info := &relaycommon.RelayInfo{StartTime: time.Now()}
			info.SetPricing(expression(test.answering))
			// A retry moved the request to a group twice as dear.
			info.PriceData.GroupRatioInfo.GroupRatio = 2
			requested := expression(test.requested)
			info.RequestedPricing = &requested
			charge := chargeText(c, info, usage)
			assert.Equal(t, test.want, charge.summary.Quota)
			assert.Equal(t, test.charged, info.BillingModelName, "the request keeps the pricing it was charged at")
			assert.Equal(t, test.charged, info.TieredBillingSnapshot.ExprString)
		})
	}
}
