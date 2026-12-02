package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A plan limited per user is limited when it is bought. Once bought it pays
// for the buyer's requests from any address, however many other holders of
// such a plan use that address or its network: the case of customer #3185 on
// 2026-12-02, refused from a shared VPN exit with an empty wallet.
func TestABoughtNewcomerPlanPaysFromAnAddressOtherHoldersUse(t *testing.T) {
	const exit = "89.167.172.11"
	truncate(t)
	newcomer := &model.SubscriptionPlan{Title: "newcomer", PriceAmount: 29.9, DurationUnit: model.SubscriptionDurationDay, DurationValue: 7, Enabled: true, MaxPurchasePerUser: 1}
	require.NoError(t, model.DB.Create(newcomer).Error)
	model.InvalidateSubscriptionPlanCache(newcomer.Id)
	t.Cleanup(func() {
		for _, table := range []string{"subscription_plans", "subscription_pre_consume_records"} {
			model.DB.Exec("DELETE FROM " + table)
		}
		model.InvalidateSubscriptionPlanCache(newcomer.Id)
	})

	now := time.Now().Unix()
	holder := func(id int, quota int) (*model.User, *model.UserSubscription) {
		user := &model.User{Id: id, Username: fmt.Sprintf("holder_%d", id), AffCode: fmt.Sprintf("holder%d", id), Quota: quota, Status: common.UserStatusEnabled}
		require.NoError(t, model.DB.Create(user).Error)
		sub := &model.UserSubscription{UserId: id, PlanId: newcomer.Id, Status: "active", Source: "order", AllowWalletOverflow: true,
			AmountTotal: 25_000_000, StartTime: now - 60, EndTime: now + 86400, CreatedAt: now - 60, UpdatedAt: now - 60}
		require.NoError(t, model.DB.Create(sub).Error)
		for _, ip := range []string{exit, "89.167.172.40"} {
			require.NoError(t, model.LOG_DB.Create(&model.Log{UserId: id, CreatedAt: now - 60, Type: model.LogTypeConsume, Ip: ip}).Error)
		}
		return user, sub
	}
	for id := 2001; id <= 2006; id++ {
		holder(id, 0)
	}
	buyer, sub := holder(3185, 0)

	for _, preference := range []string{"subscription_first", "subscription_only", "wallet_first"} {
		gin.SetMode(gin.TestMode)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		c.Request.RemoteAddr = exit + ":4000"
		c.Set(string(constant.ContextKeyLanguage), "zh-CN")
		info := &relaycommon.RelayInfo{UserId: buyer.Id, RequestId: "use-" + preference, OriginModelName: "claude-sonnet-5-5", IsPlayground: true}
		info.UserSetting.BillingPreference = preference

		session, apiErr := NewBillingSession(c, info, 10_000)
		require.Nil(t, apiErr, preference)
		assert.Equal(t, BillingSourceSubscription, session.funding.Source(), preference)
	}
	var used model.UserSubscription
	require.NoError(t, model.DB.First(&used, sub.Id).Error)
	assert.Equal(t, int64(30_000), used.AmountUsed, "the plan paid all three reservations")
	quota, err := model.GetUserQuota(buyer.Id, false)
	require.NoError(t, err)
	assert.Zero(t, quota, "the empty wallet was never asked")
}
