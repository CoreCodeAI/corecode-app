package model

import "gorm.io/gorm/clause"

// InsightBalance keeps the first observation per UTC hour. The actual sample
// time determines which local day and partial range can include it.
type InsightBalance struct {
	HourStart int64 `gorm:"primaryKey;autoIncrement:false"`
	SampledAt int64
	Quota     int64
}

func RecordInsightBalance(now int64) error {
	row := InsightBalance{HourStart: insightHourKey(now), SampledAt: now}
	var count int64
	if err := DB.Model(&InsightBalance{}).Where("hour_start = ?", row.HourStart).Count(&count).Error; err != nil || count != 0 {
		return err
	}
	if err := DB.Model(&User{}).Where("role < ? AND quota > 0", customerRoleBound).Select("COALESCE(SUM(quota), 0)").Scan(&row.Quota).Error; err != nil {
		return err
	}
	return DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func readDailyBalances(r InsightsRange, days map[int64]*FinanceDay) error {
	var samples []InsightBalance
	if err := DB.Where("hour_start >= ? AND hour_start < ? AND sampled_at >= ? AND sampled_at < ?", insightHourKey(r.Start), r.End, r.Start, r.End).Order("hour_start").Find(&samples).Error; err != nil {
		return err
	}
	for _, sample := range samples {
		value := quotaUSD(sample.Quota)
		days[r.DayStart(sample.SampledAt)].LiabilityUSD = &value
	}
	return nil
}
