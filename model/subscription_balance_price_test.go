package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A plan paid from the balance costs what topping up its price would credit.
func TestSubscriptionBalanceQuotaFollowsTheTopUpPrice(t *testing.T) {
	price, quotaPerUnit := operation_setting.Price, common.QuotaPerUnit
	t.Cleanup(func() { operation_setting.Price, common.QuotaPerUnit = price, quotaPerUnit })
	common.QuotaPerUnit = 500000

	for name, tc := range map[string]struct {
		price  float64
		amount float64
		want   int
	}{
		"corecode.live, one yuan a unit": {1, 9.9, 4950000},
		"corecode.live, a third plan":    {1, 39.9, 19950000},
		"Iskra, 82 rubles a unit":        {82, 299, 1823171},
		"free":                           {82, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			operation_setting.Price = tc.price
			quota, err := calcSubscriptionBalanceQuota(tc.amount)
			require.NoError(t, err)
			assert.Equal(t, tc.want, quota)
		})
	}

	operation_setting.Price = 0
	_, err := calcSubscriptionBalanceQuota(299)
	assert.Error(t, err)
}
