package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A counter's cost is the rise between two readings, charged to the day the
// later one falls on: the reading before the range is the baseline, a channel
// first read inside the range charges nothing for its history and starts
// there, and a counter that fell charges only its rises.
func TestMeterSpend(t *testing.T) {
	r := InsightsRange{Start: 1000 * 86400, End: 1003 * 86400}
	spent, since := meterSpend(r, []UpstreamMeterRead{
		// Channel 1: the baseline is before the range, so only the rise from
		// it counts, and each later rise is charged to its own day.
		{ChannelId: 1, ReadAt: 999 * 86400, UsedUSD: 10},
		{ChannelId: 1, ReadAt: 1000*86400 + 60, UsedUSD: 15},
		{ChannelId: 1, ReadAt: 1001*86400 + 60, UsedUSD: 21},
		// Channel 2: first read inside the range, so its 500 of history is
		// not charged and its cost begins at that reading; the fall to 500 is
		// a replaced account.
		{ChannelId: 2, ReadAt: 1000*86400 + 60, UsedUSD: 5900},
		{ChannelId: 2, ReadAt: 1001*86400 + 60, UsedUSD: 500},
		{ChannelId: 2, ReadAt: 1002*86400 + 60, UsedUSD: 507},
		// Channel 4: created inside the range, so nothing was spent under it
		// before the range and its first reading is charged as it stands.
		{ChannelId: 4, ReadAt: 1001*86400 + 600, UsedUSD: 40},
		{ChannelId: 4, ReadAt: 1002*86400 + 600, UsedUSD: 44},
		// Channel 3: read only after the range ends.
		{ChannelId: 3, ReadAt: 1003 * 86400, UsedUSD: 900},
	}, map[int]int64{
		1: 900 * 86400,
		2: 900 * 86400,
		3: 900 * 86400,
		4: 1001 * 86400,
	})
	assert.Equal(t, map[meterRise]float64{
		{channel: 1, day: 1000 * 86400, read: 1000*86400 + 60}:  5,
		{channel: 1, day: 1001 * 86400, read: 1001*86400 + 60}:  6,
		{channel: 2, day: 1002 * 86400, read: 1002*86400 + 60}:  7,
		{channel: 4, day: 1001 * 86400, read: 1001*86400 + 600}: 40,
		{channel: 4, day: 1002 * 86400, read: 1002*86400 + 600}: 4,
	}, spent)
	// A counter with a reading before the range covers all of it; the one
	// first read inside starts at that reading; the one created inside it is
	// charged whole and so starts nowhere.
	assert.Equal(t, map[int]int64{2: 1000*86400 + 60}, since)
}

// The day a rise falls on is the viewer's day, so a reading after the viewer's
// midnight belongs to the day that began at the offset's midnight.
func TestMeterSpendViewerDay(t *testing.T) {
	r := InsightsRange{Start: 1000 * 86400, End: 1002 * 86400, Offset: 8 * 3600}
	spent, since := meterSpend(r, []UpstreamMeterRead{
		{ChannelId: 1, ReadAt: 999 * 86400, UsedUSD: 0},
		// 20:00 UTC is 04:00 of the next viewer day, which began at 16:00 UTC.
		{ChannelId: 1, ReadAt: 1000*86400 + 20*3600, UsedUSD: 3},
	}, map[int]int64{1: 900 * 86400})
	assert.Equal(t, map[meterRise]float64{
		{channel: 1, day: 1000*86400 + 16*3600, read: 1000*86400 + 20*3600}: 3,
	}, spent)
	assert.Empty(t, since)
}

// A channel read both per request and by a counter owes whichever is larger:
// rows that cover only part of the traffic are topped up by the counter, never
// charged twice.
func TestUpstreamMeterTopsUpRequestRows(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useInsightsTestDB(t, dialect)
			previousMap := common.OptionMap
			common.OptionMap = map[string]string{}
			t.Cleanup(func() { common.OptionMap = previousMap })

			const day = int64(1759248000)
			dollar := int64(common.QuotaPerUnit)
			site := "https://usdj.example.cc"
			require.NoError(t, DB.Create(&[]Channel{
				{Id: 31, Name: "partly read", Type: 1, Key: "k31", Status: common.ChannelStatusEnabled, BaseURL: &site},
			}).Error)
			alice := registerAffiliateTestUser(t, "alice", "")
			require.NoError(t, LOG_DB.Create(&[]Log{
				{UserId: alice.Id, Username: "alice", Type: LogTypeConsume, CreatedAt: day + 14*3600, UseTime: 1, ChannelId: 31, ModelName: "claude-a", Quota: int(3 * dollar), Other: `{}`},
				{UserId: alice.Id, Username: "alice", Type: LogTypeConsume, CreatedAt: day + 15*3600, UseTime: 1, ChannelId: 31, ModelName: "claude-b", Quota: int(dollar), Other: `{}`},
			}).Error)
			_, err := SaveUpstreamCosts([]UpstreamCost{
				{ChannelId: 31, RequestId: "r1", CreatedAt: day + 14*3600, ModelName: "claude-a", Quota: dollar, QuotaPerUnit: float64(dollar), GroupName: "Claude"},
			})
			require.NoError(t, err)
			for _, read := range []UpstreamMeterRead{
				{ChannelId: 31, ReadAt: day + 11*3600, UsedUSD: 1000},
				{ChannelId: 31, ReadAt: day + 20*3600, UsedUSD: 1009},
			} {
				require.NoError(t, SaveUpstreamMeterRead(read))
			}

			r := InsightsRange{Start: day + 12*3600, End: day + 36*3600, Offset: 8 * 3600}
			insights, err := GetUpstreamInsights(r)
			require.NoError(t, err)
			var row UpstreamChannel
			for _, channel := range insights.Channels {
				if channel.ID == 31 {
					row = channel
				}
			}
			assert.Equal(t, UpstreamCostGranularityMeter, row.CostGranularity, "the counter owed more than the rows")
			assert.Zero(t, row.CostSince, "a counter read before the range covers all of it")
			assert.InDelta(t, 9, row.CostUSD, 1e-9, "not 1 and not 10")

			var dayCost float64
			for _, d := range insights.Daily {
				if d.ChannelID == 31 {
					dayCost += d.CostUSD
				}
			}
			assert.InDelta(t, 9, dayCost, 1e-9, "the days carry the topped-up figure")

			costs := map[string]float64{}
			for _, model := range insights.Models {
				if model.ChannelID == 31 {
					costs[model.Model] = model.CostUSD
				}
			}
			assert.Equal(t, map[string]float64{"claude-a": 7, "claude-b": 2}, costs, "the row keeps its own model, the shortfall splits by charge")

			// Rows that already exceed the counter keep their own granularity.
			_, err = SaveUpstreamCosts([]UpstreamCost{
				{ChannelId: 31, RequestId: "r2", CreatedAt: day + 15*3600, ModelName: "claude-b", Quota: 20 * dollar, QuotaPerUnit: float64(dollar), GroupName: "Claude"},
			})
			require.NoError(t, err)
			richer, err := GetUpstreamInsights(r)
			require.NoError(t, err)
			for _, channel := range richer.Channels {
				if channel.ID == 31 {
					assert.Equal(t, UpstreamCostGranularityRequest, channel.CostGranularity)
					assert.InDelta(t, 21, channel.CostUSD, 1e-9)
				}
			}
		})
	}
}

// A counter first read inside the range can only cost what it rose by from
// there, so the channel says where its cost begins and the panel can call its
// margin overstated instead of printing a rate over days that cost nothing.
func TestUpstreamMeterStartsInsideTheRange(t *testing.T) {
	useInsightsTestDB(t, "sqlite")
	previousMap := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() { common.OptionMap = previousMap })

	const day = int64(1759248000)
	dollar := int64(common.QuotaPerUnit)
	site := "https://aiyun.example.com"
	require.NoError(t, DB.Create(&[]Channel{
		{Id: 32, Name: "first read today", Type: 1, Key: "k32", Status: common.ChannelStatusEnabled, BaseURL: &site},
	}).Error)
	alice := registerAffiliateTestUser(t, "alice", "")
	require.NoError(t, LOG_DB.Create(&Log{
		UserId: alice.Id, Username: "alice", Type: LogTypeConsume, CreatedAt: day + 14*3600, UseTime: 1, ChannelId: 32, ModelName: "claude-a", Quota: int(3 * dollar), Other: `{}`,
	}).Error)
	for _, read := range []UpstreamMeterRead{
		{ChannelId: 32, ReadAt: day + 13*3600, UsedUSD: 4000},
		{ChannelId: 32, ReadAt: day + 20*3600, UsedUSD: 4004},
	} {
		require.NoError(t, SaveUpstreamMeterRead(read))
	}

	r := InsightsRange{Start: day + 12*3600, End: day + 36*3600, Offset: 8 * 3600}
	insights, err := GetUpstreamInsights(r)
	require.NoError(t, err)
	var row UpstreamChannel
	for _, channel := range insights.Channels {
		if channel.ID == 32 {
			row = channel
		}
	}
	assert.Equal(t, UpstreamCostGranularityMeter, row.CostGranularity)
	assert.InDelta(t, 4, row.CostUSD, 1e-9)
	assert.Equal(t, day+13*3600, row.CostSince, "the cost begins at the first reading the range has")
	assert.InDelta(t, 3, row.RevenueUSD, 1e-9)
}
