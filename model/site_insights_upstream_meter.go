package model

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CoreCode fork: the spend counter of an upstream that bills no request. A
// site that reports what a key spent in total, and nothing per request and
// nothing per day, is read as a cumulative counter: its cost for a range is
// the rise between two readings. The reader lives in
// service/upstream_cost_task.go; the view spreads the rise over the channel's
// models by the charge each carried.

// UpstreamMeterRead is one reading of a channel's cumulative spend counter.
// UsedUSD is what the upstream says the key spent since its account was
// opened, in dollars. ReadAt is the Unix second it was read.
type UpstreamMeterRead struct {
	ChannelId int     `gorm:"primaryKey;autoIncrement:false"`
	ReadAt    int64   `gorm:"primaryKey;autoIncrement:false;index"`
	UsedUSD   float64 `gorm:"not null;default:0"`
}

// SaveUpstreamMeterRead stores one reading. Several servers read at once, so a
// reading already stored is kept as it is.
func SaveUpstreamMeterRead(row UpstreamMeterRead) error {
	return DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

// ReadUpstreamMeterReads returns the readings taken in [from, to), ordered per
// channel by time, which is the order the rise between two of them needs.
func ReadUpstreamMeterReads(from, to int64) ([]UpstreamMeterRead, error) {
	var rows []UpstreamMeterRead
	err := DB.Where("read_at >= ? AND read_at < ?", from, to).Order("channel_id, read_at").Find(&rows).Error
	return rows, err
}

// PruneUpstreamMeterReads deletes the readings older than the retention, and
// keeps the newest one before it: that reading is the baseline the oldest
// stored rise is measured from.
func PruneUpstreamMeterReads(now int64) error {
	cutoff := now - UpstreamCostRetentionDays*86400
	return DB.Transaction(func(tx *gorm.DB) error {
		var baseline []UpstreamMeterRead
		if err := tx.Raw(`SELECT m.* FROM upstream_meter_reads m
			JOIN (SELECT channel_id, MAX(read_at) AS read_at FROM upstream_meter_reads WHERE read_at < ? GROUP BY channel_id) b
			ON b.channel_id = m.channel_id AND b.read_at = m.read_at`, cutoff).Scan(&baseline).Error; err != nil {
			return err
		}
		if err := tx.Where("read_at < ?", cutoff).Delete(&UpstreamMeterRead{}).Error; err != nil {
			return err
		}
		if len(baseline) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&baseline).Error
	})
}
