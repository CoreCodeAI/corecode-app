package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every active subscription takes part in a reservation, the newcomer plan
// included, and the one that ends first pays.
func TestPreConsumeUserSubscriptionDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useAffiliateTestDB(t, dialect)
			now := common.GetTimestamp()
			newcomer := &SubscriptionPlan{Title: "newcomer", PriceAmount: 29.9, DurationUnit: SubscriptionDurationDay, DurationValue: 7, Enabled: true, MaxPurchasePerUser: 1}
			monthly := &SubscriptionPlan{Title: "monthly", PriceAmount: 99, DurationUnit: SubscriptionDurationDay, DurationValue: 30, Enabled: true}
			for _, plan := range []*SubscriptionPlan{newcomer, monthly} {
				require.NoError(t, DB.Create(plan).Error)
				InvalidateSubscriptionPlanCache(plan.Id)
				t.Cleanup(func() { InvalidateSubscriptionPlanCache(plan.Id) })
			}
			user := registerAffiliateTestUser(t, "reserve_user", "")

			ok, err := HasActiveUserSubscription(user.Id)
			require.NoError(t, err)
			assert.False(t, ok)
			_, err = PreConsumeUserSubscription("req-reserve-0", user.Id, "claude-sonnet-5-5", 0, 100)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "no active subscription")

			bought := &UserSubscription{UserId: user.Id, PlanId: newcomer.Id, Status: "active", Source: "order", AllowWalletOverflow: true,
				AmountTotal: 1000, StartTime: now - 60, EndTime: now + 3600, CreatedAt: now - 60, UpdatedAt: now - 60}
			paid := &UserSubscription{UserId: user.Id, PlanId: monthly.Id, Status: "active", Source: "order", AllowWalletOverflow: false,
				AmountTotal: 1000, StartTime: now - 60, EndTime: now + 7200, CreatedAt: now - 60, UpdatedAt: now - 60}
			require.NoError(t, DB.Create(bought).Error)
			require.NoError(t, DB.Create(paid).Error)

			ok, err = HasActiveUserSubscription(user.Id)
			require.NoError(t, err)
			assert.True(t, ok)
			allowed, err := UserActiveSubscriptionsAllowWalletOverflow(user.Id)
			require.NoError(t, err)
			assert.False(t, allowed, "one active subscription refuses wallet overflow")

			result, err := PreConsumeUserSubscription("req-reserve-1", user.Id, "claude-sonnet-5-5", 0, 100)
			require.NoError(t, err)
			assert.Equal(t, bought.Id, result.UserSubscriptionId, "the newcomer plan ends first and pays")

			result, err = PreConsumeUserSubscriptionUpTo("req-reserve-2", user.Id, 950)
			require.NoError(t, err)
			assert.Equal(t, paid.Id, result.UserSubscriptionId, "the plan that holds the whole amount pays")
			assert.Equal(t, int64(950), result.PreConsumed)
		})
	}
}
