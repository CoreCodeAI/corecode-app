package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const balanceTestNow = int64(1_800_000_000 / 3600 * 3600)

type balanceReminderFixture struct {
	t        *testing.T
	received map[string][]string
	failing  bool
	url      string
}

func newBalanceReminderFixture(t *testing.T) *balanceReminderFixture {
	previousDB, previousClient, previousWorker := model.DB, httpClient, system_setting.WorkerUrl
	previousCache, previousRedis := common.MemoryCacheEnabled, common.RedisEnabled
	previousLimit, previousRemind := constant.NotifyLimitCount, common.QuotaRemindEnabled
	fetch := system_setting.GetFetchSetting()
	previousFetch := *fetch
	t.Cleanup(func() {
		model.DB, httpClient, system_setting.WorkerUrl = previousDB, previousClient, previousWorker
		common.MemoryCacheEnabled, common.RedisEnabled = previousCache, previousRedis
		constant.NotifyLimitCount, common.QuotaRemindEnabled = previousLimit, previousRemind
		*fetch = previousFetch
	})
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, database.AutoMigrate(&model.User{}, &model.QuotaData{}, &model.InsightUserHour{}, &model.BalanceReminder{}))
	model.DB = database
	common.MemoryCacheEnabled, common.RedisEnabled, common.QuotaRemindEnabled = false, false, true
	constant.NotifyLimitCount = 1000

	f := &balanceReminderFixture{t: t, received: map[string][]string{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.failing {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var payload WebhookPayload
		if err := common.DecodeJson(r.Body, &payload); err == nil {
			name := strings.TrimPrefix(r.URL.Path, "/")
			f.received[name] = append(f.received[name], payload.Title+"\n"+payload.Content)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	httpClient, system_setting.WorkerUrl = server.Client(), ""
	fetch.EnableSSRFProtection = false
	f.url = server.URL
	return f
}

func usd(amount float64) int { return int(amount * common.QuotaPerUnit) }

func (f *balanceReminderFixture) user(name string, role int, balance float64, change func(*dto.UserSetting)) int {
	setting := dto.UserSetting{NotifyType: dto.NotifyTypeWebhook, WebhookUrl: f.url + "/" + name}
	if change != nil {
		change(&setting)
	}
	encoded, err := common.Marshal(setting)
	require.NoError(f.t, err)
	user := &model.User{Username: name, Role: role, Status: common.UserStatusEnabled, Quota: usd(balance), Setting: string(encoded), AffCode: name}
	require.NoError(f.t, model.DB.Create(user).Error)
	return user.Id
}

func (f *balanceReminderFixture) spend(userId int, hoursAgo int64, amount float64) {
	require.NoError(f.t, model.DB.Create(&model.QuotaData{UserID: userId, CreatedAt: balanceTestNow - hoursAgo*3600, Quota: usd(amount)}).Error)
}

func (f *balanceReminderFixture) balance(userId int, amount float64) {
	require.NoError(f.t, model.DB.Model(&model.User{}).Where("id = ?", userId).Update("quota", usd(amount)).Error)
}

// A customer spending $240 a day hears once under 24 hours and once under 3,
// again only after a top-up and a day, and never for having been low already
// when the task first looked.
func TestBalanceReminderFollowsHoursLeft(t *testing.T) {
	f := newBalanceReminderFixture(t)
	id := f.user("heavy", common.RoleCommonUser, 1000, nil)
	f.spend(id, 1, 240)
	already := f.user("already-low", common.RoleCommonUser, 100, nil)
	f.spend(already, 1, 240)

	for _, step := range []struct {
		name    string
		after   int64
		balance float64
		sent    int
	}{
		{"first look", 0, 1000, 0},
		{"exactly a day left", 300, 240, 0},
		{"under a day", 600, 235, 1},
		{"still under a day", 900, 100, 1},
		{"under three hours", 1200, 25, 2},
		{"still under three hours", 1500, 10, 2},
		{"small top-up", 1800, 100, 2},
		{"under three hours again the same day", 2100, 20, 2},
		{"large top-up", 2400, 900, 2},
		{"under a day again the same day", 2700, 200, 2},
		{"topped up", 3000, 900, 2},
		{"under a day a day after the first notice", 600 + 24*3600, 200, 3},
	} {
		f.balance(id, step.balance)
		if step.after >= 24*3600 {
			f.spend(id, -24, 240)
		}
		RunBalanceRemindersOnce(balanceTestNow + step.after)
		assert.Len(t, f.received["heavy"], step.sent, step.name)
	}
	assert.Empty(t, f.received["already-low"])
	assert.Contains(t, f.received["heavy"][0], "about 24 h")
	assert.Contains(t, f.received["heavy"][0], "$235.00")
	assert.Contains(t, f.received["heavy"][0], "$240.00 a day")
	assert.Contains(t, f.received["heavy"][1], "about 3 h")
}

func TestBalanceReminderLeavesOthersAlone(t *testing.T) {
	f := newBalanceReminderFixture(t)
	off := false
	users := map[string]int{
		"reminded":      f.user("reminded", common.RoleCommonUser, 1000, func(s *dto.UserSetting) { s.LanguageHint = "zh-CN" }),
		"switched-off":  f.user("switched-off", common.RoleCommonUser, 1000, func(s *dto.UserSetting) { s.QuotaWarningEnabled = &off }),
		"own-threshold": f.user("own-threshold", common.RoleCommonUser, 1000, func(s *dto.UserSetting) { s.QuotaWarningThreshold = 5000 }),
		"staff":         f.user("staff", common.RoleAdminUser, 1000, nil),
		"light":         f.user("light", common.RoleCommonUser, 1000, nil),
		"on-a-plan":     f.user("on-a-plan", common.RoleCommonUser, 1000, nil),
		"idle":          f.user("idle", common.RoleCommonUser, 1000, nil),
		"spent":         f.user("spent", common.RoleCommonUser, 1000, nil),
	}
	for name, id := range users {
		switch name {
		case "light":
			f.spend(id, 1, 19)
		case "idle":
			f.spend(id, 48, 1680)
		default:
			f.spend(id, 1, 240)
		}
	}
	require.NoError(t, model.DB.Create(&model.InsightUserHour{HourStart: balanceTestNow - 5*3600, UserId: users["on-a-plan"], Quota: 1000, WalletQuota: 50}).Error)
	require.NoError(t, model.DB.Create(&model.InsightUserHour{HourStart: balanceTestNow - 5*3600, UserId: users["reminded"], Quota: 1000, WalletQuota: 1000}).Error)

	RunBalanceRemindersOnce(balanceTestNow)
	for name, id := range users {
		f.balance(id, 10)
		if name == "spent" {
			f.balance(id, -1)
		}
	}
	common.QuotaRemindEnabled = false
	RunBalanceRemindersOnce(balanceTestNow + 300)
	assert.Empty(t, f.received, "the site switch is off")
	common.QuotaRemindEnabled = true
	RunBalanceRemindersOnce(balanceTestNow + 600)
	require.Len(t, f.received, 1)
	require.Len(t, f.received["reminded"], 1)
	assert.Contains(t, f.received["reminded"][0], "1 小时")
}

// A notice that could not be sent goes out on the next pass, and two runners
// that read the same row send one.
func TestBalanceReminderClaim(t *testing.T) {
	f := newBalanceReminderFixture(t)
	id := f.user("heavy", common.RoleCommonUser, 1000, nil)
	f.spend(id, 1, 240)
	RunBalanceRemindersOnce(balanceTestNow)
	f.balance(id, 100)
	f.failing = true
	RunBalanceRemindersOnce(balanceTestNow + 300)
	assert.Empty(t, f.received)
	f.failing = false

	stored, err := model.BalanceReminders([]int{id})
	require.NoError(t, err)
	users, err := model.BalanceReminderUsers([]int{id})
	require.NoError(t, err)
	spend := model.WalletSpend{UserId: id, Week: int64(usd(240)), Day: int64(usd(240))}
	first, err := remindOfBalance(users[0], spend, stored[id], true, balanceTestNow+600)
	require.NoError(t, err)
	second, err := remindOfBalance(users[0], spend, stored[id], true, balanceTestNow+600)
	require.NoError(t, err)
	assert.True(t, first)
	assert.False(t, second)
	assert.Len(t, f.received["heavy"], 1)
}
