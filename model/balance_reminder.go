package model

import (
	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm/clause"
)

// BalanceReminder is how far a customer's wallet had run down when the
// balance reminder task last looked, and when each level was last mailed.
// Level only rises through ClaimBalanceReminder, so one runner sends a notice.
type BalanceReminder struct {
	UserId int `gorm:"primaryKey;autoIncrement:false"`
	Level  int `gorm:"not null;default:0"`
	// LowSentAt and UrgentSentAt are when levels 1 and 2 were last sent.
	LowSentAt    int64 `gorm:"not null;default:0"`
	UrgentSentAt int64 `gorm:"not null;default:0"`
}

// WalletSpend is what a customer's wallet paid over the last week and the
// last day, in quota units.
type WalletSpend struct {
	UserId int
	Week   int64
	Day    int64
}

// RecentWalletSpend returns the wallet spend of every user with usage since
// weekStart. quota_data is current to within minutes but also counts what
// plans paid; insight_user_hours splits the two but runs hours behind. So each
// total is scaled by the wallet's share of the user's stored hours, or taken
// whole for a user who has none yet.
func RecentWalletSpend(weekStart int64, dayStart int64) ([]WalletSpend, error) {
	var used []WalletSpend
	if err := DB.Model(&QuotaData{}).
		Select("user_id, SUM(quota) AS week, SUM(CASE WHEN created_at >= ? THEN quota ELSE 0 END) AS day", dayStart).
		Where("created_at >= ?", weekStart).
		Group("user_id").Scan(&used).Error; err != nil {
		return nil, err
	}
	var hours []struct {
		UserId int
		Quota  int64
		Wallet int64
	}
	if err := DB.Model(&InsightUserHour{}).
		Select("user_id, SUM(quota) AS quota, SUM(wallet_quota) AS wallet").
		Where("hour_start >= ?", weekStart).
		Group("user_id").Scan(&hours).Error; err != nil {
		return nil, err
	}
	share := make(map[int]float64, len(hours))
	for _, row := range hours {
		if row.Quota > 0 {
			share[row.UserId] = min(1, max(0, float64(row.Wallet)/float64(row.Quota)))
		}
	}
	for i := range used {
		if part, ok := share[used[i].UserId]; ok {
			used[i].Week = int64(float64(used[i].Week) * part)
			used[i].Day = int64(float64(used[i].Day) * part)
		}
	}
	return used, nil
}

// BalanceReminderUsers returns the enabled customers among ids with the
// columns a reminder needs. Staff are left out.
func BalanceReminderUsers(ids []int) ([]User, error) {
	var users []User
	if len(ids) == 0 {
		return users, nil
	}
	err := DB.Select("id", "email", "quota", "setting").
		Where("id IN ? AND status = ? AND role < ?", ids, common.UserStatusEnabled, customerRoleBound).
		Find(&users).Error
	return users, err
}

// BalanceReminders returns the stored reminder rows of ids by user.
func BalanceReminders(ids []int) (map[int]BalanceReminder, error) {
	stored := make(map[int]BalanceReminder, len(ids))
	if len(ids) == 0 {
		return stored, nil
	}
	var rows []BalanceReminder
	if err := DB.Where("user_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		stored[row.UserId] = row
	}
	return stored, nil
}

// StartBalanceReminder stores a user's first level. An existing row stays.
func StartBalanceReminder(userId int, level int) error {
	return DB.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&BalanceReminder{UserId: userId, Level: level}).Error
}

// ClaimBalanceReminder replaces the row previous was read as with next. It
// reports whether this call made the change; false means another runner did.
func ClaimBalanceReminder(previous BalanceReminder, next BalanceReminder) (bool, error) {
	result := DB.Model(&BalanceReminder{}).
		Where("user_id = ? AND level = ? AND low_sent_at = ? AND urgent_sent_at = ?",
			previous.UserId, previous.Level, previous.LowSentAt, previous.UrgentSentAt).
		Updates(map[string]any{
			"level":          next.Level,
			"low_sent_at":    next.LowSentAt,
			"urgent_sent_at": next.UrgentSentAt,
		})
	return result.RowsAffected == 1, result.Error
}
