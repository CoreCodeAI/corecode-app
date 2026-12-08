package model

import (
	"fmt"
	"math/big"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useCrmLeadTestDB is useAffiliateTestDB with the lead and chain-deposit
// tables and the prompt switched on at its default ¥300 threshold.
func useCrmLeadTestDB(t *testing.T, dialect string) {
	t.Helper()
	useAffiliateTestDB(t, dialect)
	tables := []any{&CrmLead{}, &ChainDepositCredit{}}
	for _, table := range tables {
		require.False(t, DB.Migrator().HasTable(table), "use an empty test database")
	}
	require.NoError(t, DB.AutoMigrate(tables...))
	previous := *operation_setting.GetCrmLeadSetting()
	*operation_setting.GetCrmLeadSetting() = operation_setting.CrmLeadSetting{Enabled: true, TopUpMinMoney: 300}
	t.Cleanup(func() {
		*operation_setting.GetCrmLeadSetting() = previous
		require.NoError(t, DB.Migrator().DropTable(tables...))
	})
}

// pendingCrmTopUp creates an unpaid online order for money CNY.
func pendingCrmTopUp(t *testing.T, userId int, money float64, provider string) string {
	t.Helper()
	tradeNo := fmt.Sprintf("crm-%d-%s", userId, common.GetRandomString(8))
	require.NoError(t, DB.Create(&TopUp{
		UserId: userId, Amount: int64(money), Money: money, TradeNo: tradeNo, PaymentMethod: provider,
		PaymentProvider: provider, Status: common.TopUpStatusPending, CreateTime: common.GetTimestamp(),
	}).Error)
	return tradeNo
}

func crmLeadOf(t *testing.T, userId int) *CrmLead {
	t.Helper()
	var leads []CrmLead
	require.NoError(t, DB.Where("user_id = ?", userId).Find(&leads).Error)
	require.LessOrEqual(t, len(leads), 1)
	if len(leads) == 0 {
		return nil
	}
	return &leads[0]
}

// A paid online, admin-completed or on-chain top-up of ¥300 or more makes the
// payer a lead, once, with the first qualifying top-up as its source. A
// smaller one, an offline transfer, a balance purchase, or any top-up while
// the prompt is off makes none.
func TestCrmLeadFromTopUps(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useCrmLeadTestDB(t, dialect)

			stripe := registerAffiliateTestUser(t, "crm_stripe", "")
			_, err := RechargeStripe(pendingCrmTopUp(t, stripe.Id, 299.99, PaymentProviderStripe), "", "")
			require.NoError(t, err)
			assert.Nil(t, crmLeadOf(t, stripe.Id), "¥299.99 is below the threshold")
			first := pendingCrmTopUp(t, stripe.Id, 300, PaymentProviderStripe)
			_, err = RechargeStripe(first, "", "")
			require.NoError(t, err)
			_, err = RechargeStripe(pendingCrmTopUp(t, stripe.Id, 800, PaymentProviderStripe), "", "")
			require.NoError(t, err)
			lead := crmLeadOf(t, stripe.Id)
			require.NotNil(t, lead, "exactly ¥300 counts")
			assert.Equal(t, CrmLeadSourceTopUp, lead.Source)
			assert.Equal(t, first, lead.SourceRef, "the first qualifying top-up stays the source")
			assert.Equal(t, 300.0, lead.SourceMoney)
			assert.Zero(t, lead.PromptedTime)
			assert.Equal(t, int64(1), lead.Revision)

			manual := registerAffiliateTestUser(t, "crm_manual", "")
			require.NoError(t, ManualCompleteTopUp(pendingCrmTopUp(t, manual.Id, 500, PaymentProviderEpay), ""))
			require.NotNil(t, crmLeadOf(t, manual.Id), "an online order an administrator completes counts")

			chain := registerAffiliateTestUser(t, "crm_chain", "")
			_, err = CreditChainDeposit(ChainDepositTotal{UserId: chain.Id, Network: "bsc", Token: "USDT", Decimals: 18, Received: new(big.Int).Mul(big.NewInt(45), big.NewInt(1e18))},
				func(dollars decimal.Decimal) (ChainDepositPrice, error) {
					return ChainDepositPrice{Amount: 320, Money: 320.4, Quota: 320 * affiliateDollar}, nil
				})
			require.NoError(t, err)
			lead = crmLeadOf(t, chain.Id)
			require.NotNil(t, lead, "an on-chain deposit counts")
			assert.Equal(t, 320.4, lead.SourceMoney)

			others := registerAffiliateTestUser(t, "crm_others", "")
			for _, provider := range []string{PaymentProviderOffline, PaymentProviderOfflineBackfill, PaymentProviderBalance} {
				NoteCrmTopUp(&TopUp{UserId: others.Id, Money: 5000, Status: common.TopUpStatusSuccess, PaymentProvider: provider, TradeNo: provider})
			}
			NoteCrmTopUp(&TopUp{UserId: others.Id, Money: 5000, Status: common.TopUpStatusPending, PaymentProvider: PaymentProviderStripe})
			assert.Nil(t, crmLeadOf(t, others.Id), "offline, balance and unpaid orders never count")

			operation_setting.GetCrmLeadSetting().Enabled = false
			off := registerAffiliateTestUser(t, "crm_off", "")
			_, err = RechargeStripe(pendingCrmTopUp(t, off.Id, 1000, PaymentProviderStripe), "", "")
			require.NoError(t, err)
			assert.Nil(t, crmLeadOf(t, off.Id), "nothing is recorded while the prompt is off")
		})
	}
}

// A lead is asked once: showing the prompt, closed or answered, ends it for
// good, and every change raises the revision the Feishu sync copies.
func TestCrmPromptIsShownOnce(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useCrmLeadTestDB(t, dialect)
			stranger := registerAffiliateTestUser(t, "crm_stranger", "")
			state, err := GetCrmPromptState(stranger.Id)
			require.NoError(t, err)
			assert.Equal(t, CrmPromptState{}, state)
			assert.ErrorIs(t, MarkCrmPromptShown(stranger.Id), ErrCrmLeadNotFound)
			assert.ErrorIs(t, SaveCrmLeadWechat(stranger.Id, "wxid_stranger"), ErrCrmLeadNotFound)

			closer := registerAffiliateTestUser(t, "crm_closer", "")
			RecordCrmLead(closer.Id, CrmLeadSourceInvoice, "17", 1200)
			RecordCrmLead(closer.Id, CrmLeadSourceTopUp, "later", 900)
			state, err = GetCrmPromptState(closer.Id)
			require.NoError(t, err)
			assert.Equal(t, CrmPromptState{Pending: true}, state)
			assert.Equal(t, CrmLeadSourceInvoice, crmLeadOf(t, closer.Id).Source, "a second trigger changes nothing")

			operation_setting.GetCrmLeadSetting().Enabled = false
			state, err = GetCrmPromptState(closer.Id)
			require.NoError(t, err)
			assert.Equal(t, CrmPromptState{}, state, "a pending prompt waits while the prompt is off")
			operation_setting.GetCrmLeadSetting().Enabled = true

			require.NoError(t, MarkCrmPromptShown(closer.Id))
			shownAt := crmLeadOf(t, closer.Id).PromptedTime
			require.NotZero(t, shownAt)
			require.NoError(t, MarkCrmPromptShown(closer.Id), "a second report from another tab is harmless")
			state, err = GetCrmPromptState(closer.Id)
			require.NoError(t, err)
			assert.Equal(t, CrmPromptState{Done: true}, state)
			assert.Equal(t, int64(2), crmLeadOf(t, closer.Id).Revision)

			require.NoError(t, SaveCrmLeadWechat(closer.Id, "wxid_closer"))
			lead := crmLeadOf(t, closer.Id)
			assert.Equal(t, "wxid_closer", lead.WechatId)
			assert.Equal(t, shownAt, lead.PromptedTime, "answering keeps the time it was shown")
			assert.Equal(t, int64(3), lead.Revision)

			answerer := registerAffiliateTestUser(t, "crm_answerer", "")
			RecordCrmLead(answerer.Id, CrmLeadSourceTopUp, "t1", 300)
			require.NoError(t, SaveCrmLeadWechat(answerer.Id, "+8613800000000"))
			lead = crmLeadOf(t, answerer.Id)
			assert.NotZero(t, lead.PromptedTime, "answering without a shown report still ends the prompt")
			state, err = GetCrmPromptState(answerer.Id)
			require.NoError(t, err)
			assert.Equal(t, CrmPromptState{Done: true}, state)

			pending, err := ListCrmLeadsToSync(10)
			require.NoError(t, err)
			require.Len(t, pending, 2)
			require.NoError(t, MarkCrmLeadSynced(pending[0].Id, pending[0].Revision, "rec1"))
			require.NoError(t, MarkCrmLeadSynced(pending[0].Id, 1, "stale"), "an older pass cannot roll the row back")
			pending, err = ListCrmLeadsToSync(10)
			require.NoError(t, err)
			require.Len(t, pending, 1)
			assert.Equal(t, "rec1", crmLeadOf(t, closer.Id).FeishuRecordId)
		})
	}
}
