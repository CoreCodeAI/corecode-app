package operation_setting

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

// CoreCode addition: the account-manager prompt (model/crm_lead.go). A
// customer who pays a large top-up or files their first invoice application
// is recorded as a possible key account, is shown the account manager's
// WeChat QR code once, and is copied to a Feishu Base where the sales team
// keeps track of them (service/crm_lead_sync.go).

// CrmLeadSetting holds the prompt's switch, its threshold and the Feishu Base
// the records are copied to.
type CrmLeadSetting struct {
	// Enabled records new leads and shows the prompt. Off, nothing is
	// recorded and no pending prompt is shown; leads already recorded still
	// sync.
	Enabled bool `json:"enabled"`
	// TopUpMinMoney is the smallest single top-up, in the CNY the customer
	// paid, that makes a lead. A top-up of exactly this amount counts.
	TopUpMinMoney float64 `json:"topup_min_money"`
	// The Feishu app the server writes as, and the Base table it writes to.
	// The app needs base:record:create, base:record:update and edit access
	// to the Base. Without all four values nothing syncs.
	FeishuAppId     string `json:"feishu_app_id"`
	FeishuAppSecret string `json:"feishu_app_secret"`
	FeishuBaseToken string `json:"feishu_base_token"`
	FeishuTableId   string `json:"feishu_table_id"`
}

// SyncReady reports whether the Feishu Base is configured.
func (s CrmLeadSetting) SyncReady() bool {
	return strings.TrimSpace(s.FeishuAppId) != "" && strings.TrimSpace(s.FeishuAppSecret) != "" &&
		strings.TrimSpace(s.FeishuBaseToken) != "" && strings.TrimSpace(s.FeishuTableId) != ""
}

var crmLeadSetting = CrmLeadSetting{
	TopUpMinMoney: 300,
}

func init() {
	config.GlobalConfig.Register("crm_lead_setting", &crmLeadSetting)
}

func GetCrmLeadSetting() *CrmLeadSetting {
	return &crmLeadSetting
}

// ValidateCrmLeadOption checks one crm_lead_setting field value before it is
// saved.
func ValidateCrmLeadOption(field string, value string) error {
	if field == "topup_min_money" {
		if number, err := strconv.ParseFloat(value, 64); err != nil || number <= 0 {
			return fmt.Errorf("The account-manager prompt's top-up threshold must be a positive amount")
		}
	}
	return nil
}
