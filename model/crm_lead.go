package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CoreCode addition: possible key accounts. A customer becomes a lead the
// first time, after this feature shipped, that they pay a single top-up of at
// least crm_lead_setting.topup_min_money CNY online or on chain, or file an
// invoice application. Each lead is shown the account manager's WeChat QR code
// once and may leave their WeChat ID. The rows are the record of who was asked
// and what they answered; the sales team's own fields (account manager,
// contact status, notes) live only in the Feishu Base the rows are copied to
// (service/crm_lead_sync.go). Offline bank transfers and purchases paid from
// the balance never make a lead.

const (
	CrmLeadSourceTopUp   = "topup"
	CrmLeadSourceInvoice = "invoice"
)

var ErrCrmLeadNotFound = errors.New("crm lead not found")

// CrmLead is one possible key account. Revision counts the changes a sync
// must copy; SyncedRevision is the last one copied to FeishuRecordId.
type CrmLead struct {
	Id             int     `json:"id"`
	UserId         int     `json:"user_id" gorm:"uniqueIndex"`
	Source         string  `json:"source" gorm:"type:varchar(16);not null;default:''"`
	SourceRef      string  `json:"source_ref" gorm:"type:varchar(255);not null;default:''"`
	SourceMoney    float64 `json:"source_money" gorm:"not null;default:0"`
	SourceTime     int64   `json:"source_time" gorm:"not null;default:0"`
	PromptedTime   int64   `json:"prompted_time" gorm:"not null;default:0"`
	WechatId       string  `json:"wechat_id" gorm:"type:varchar(64);not null;default:''"`
	WechatTime     int64   `json:"wechat_time" gorm:"not null;default:0"`
	Revision       int64   `json:"revision" gorm:"not null;default:1"`
	SyncedRevision int64   `json:"synced_revision" gorm:"not null;default:0"`
	FeishuRecordId string  `json:"feishu_record_id" gorm:"type:varchar(64);not null;default:''"`
	SyncError      string  `json:"sync_error" gorm:"type:varchar(255);not null;default:''"`
	CreatedAt      int64   `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      int64   `json:"updated_at" gorm:"autoUpdateTime"`
}

// RecordCrmLead makes userId a lead unless they already are one. It never
// fails the caller: a payment or an application that went through stays
// through, so an error is only logged.
func RecordCrmLead(userId int, source string, sourceRef string, money float64) {
	if !operation_setting.GetCrmLeadSetting().Enabled || userId <= 0 {
		return
	}
	lead := &CrmLead{
		UserId:      userId,
		Source:      source,
		SourceRef:   sourceRef,
		SourceMoney: decimal.NewFromFloat(money).Round(2).InexactFloat64(),
		SourceTime:  common.GetTimestamp(),
		Revision:    1,
	}
	result := DB.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoNothing: true}).Create(lead)
	if result.Error != nil {
		common.SysError(common.LogText("crm lead not recorded user_id=%d source=%s error=%q", userId, source, result.Error.Error()))
		return
	}
	if result.RowsAffected == 1 {
		common.SysLog(common.LogText("crm lead recorded user_id=%d source=%s ref=%s money=%.2f", userId, source, sourceRef, lead.SourceMoney))
	}
}

// NoteCrmTopUp makes a completed top-up's payer a lead when the top-up was
// paid online or on chain and reaches the threshold.
func NoteCrmTopUp(topUp *TopUp) {
	if topUp == nil || topUp.Status != common.TopUpStatusSuccess {
		return
	}
	switch topUp.PaymentProvider {
	case PaymentProviderBalance, PaymentProviderOffline, PaymentProviderOfflineBackfill:
		return
	}
	paid := decimal.NewFromFloat(topUp.Money).Round(2)
	if paid.LessThan(decimal.NewFromFloat(operation_setting.GetCrmLeadSetting().TopUpMinMoney)) {
		return
	}
	RecordCrmLead(topUp.UserId, CrmLeadSourceTopUp, topUp.TradeNo, topUp.Money)
}

// CrmPromptState is what the console needs: Pending shows the prompt, Done
// means it was shown and will never be again.
type CrmPromptState struct {
	Pending bool `json:"pending"`
	Done    bool `json:"done"`
}

func GetCrmPromptState(userId int) (CrmPromptState, error) {
	var lead CrmLead
	err := DB.Select("id", "prompted_time").Where("user_id = ?", userId).Take(&lead).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return CrmPromptState{}, nil
	}
	if err != nil {
		return CrmPromptState{}, err
	}
	if lead.PromptedTime > 0 {
		return CrmPromptState{Done: true}, nil
	}
	return CrmPromptState{Pending: operation_setting.GetCrmLeadSetting().Enabled}, nil
}

// MarkCrmPromptShown records that the prompt was shown. Closing it counts:
// the prompt is shown once whatever the customer does with it.
func MarkCrmPromptShown(userId int) error {
	result := DB.Model(&CrmLead{}).Where("user_id = ? AND prompted_time = 0", userId).
		Updates(map[string]any{"prompted_time": common.GetTimestamp(), "revision": gorm.Expr("revision + 1")})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		var count int64
		if err := DB.Model(&CrmLead{}).Where("user_id = ?", userId).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrCrmLeadNotFound
		}
	}
	return nil
}

// SaveCrmLeadWechat stores the WeChat ID a lead left in the prompt. Leaving
// one also marks the prompt shown.
func SaveCrmLeadWechat(userId int, wechatId string) error {
	now := common.GetTimestamp()
	result := DB.Model(&CrmLead{}).Where("user_id = ?", userId).Updates(map[string]any{
		"wechat_id":     wechatId,
		"wechat_time":   now,
		"prompted_time": gorm.Expr("CASE WHEN prompted_time = 0 THEN ? ELSE prompted_time END", now),
		"revision":      gorm.Expr("revision + 1"),
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrCrmLeadNotFound
	}
	return nil
}

// ListCrmLeadsToSync returns up to limit leads with changes not yet copied
// to Feishu, oldest first.
func ListCrmLeadsToSync(limit int) ([]*CrmLead, error) {
	var leads []*CrmLead
	err := DB.Where("revision > synced_revision").Order("id").Limit(limit).Find(&leads).Error
	return leads, err
}

// MarkCrmLeadSynced records that revision was copied to recordId. A change
// made meanwhile has a higher revision and is copied on the next pass.
func MarkCrmLeadSynced(id int, revision int64, recordId string) error {
	return DB.Model(&CrmLead{}).Where("id = ? AND synced_revision < ?", id, revision).
		Updates(map[string]any{"synced_revision": revision, "feishu_record_id": recordId, "sync_error": ""}).Error
}

// NoteCrmLeadSyncError keeps the last sync failure on the row, for people.
func NoteCrmLeadSyncError(id int, message string) error {
	if runes := []rune(message); len(runes) > 255 {
		message = string(runes[:255])
	}
	return DB.Model(&CrmLead{}).Where("id = ?", id).Update("sync_error", message).Error
}

// CrmLeadUser is the part of a lead's account the Feishu Base shows.
type CrmLeadUser struct {
	Id       int
	Username string
	Email    string
}

// CrmLeadUsers returns the accounts of userIds, keyed by id.
func CrmLeadUsers(userIds []int) (map[int]CrmLeadUser, error) {
	users := make(map[int]CrmLeadUser, len(userIds))
	if len(userIds) == 0 {
		return users, nil
	}
	var rows []CrmLeadUser
	if err := DB.Model(&User{}).Select("id", "username", "email").Where("id IN ?", userIds).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		users[row.Id] = row
	}
	return users, nil
}
