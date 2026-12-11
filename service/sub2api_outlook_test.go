package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sub2APIOutlookWindow(utilization float64, cost *float64, capacity *float64, reset time.Time) *sub2APIQuotaWindow {
	return &sub2APIQuotaWindow{Utilization: utilization, ResetsAt: &reset, Cost: cost, CapacityUSD: capacity}
}

func ptr[T any](value T) *T { return &value }

func TestSub2APIWindowCapacityPrefersTheMeasuredSize(t *testing.T) {
	reset := sub2APIQuotaTestNow.Add(time.Hour)
	capacity, ok := sub2APIWindowCapacity(sub2APIOutlookWindow(40, ptr(10.0), ptr(90.0), reset))
	require.True(t, ok)
	assert.Equal(t, 90.0, capacity)

	// Sub2API's console estimate: the window's cost over its whole reading.
	capacity, ok = sub2APIWindowCapacity(sub2APIOutlookWindow(40, ptr(10.0), nil, reset))
	require.True(t, ok)
	assert.InDelta(t, 25.0, capacity, 1e-9)

	_, ok = sub2APIWindowCapacity(sub2APIOutlookWindow(0, ptr(0.0), nil, reset))
	assert.False(t, ok, "an idle window has no size")
}

func TestSub2APIOutlookAccountsCountSupplyTheWayTheRelayServes(t *testing.T) {
	now := sub2APIQuotaTestNow
	nowMS := now.UnixMilli()
	reset := now.Add(2 * time.Hour)
	cooling := now.Add(30 * time.Minute)
	snapshot := &sub2APIQuotaSnapshot{Accounts: []sub2APIQuotaAccount{
		{ID: 1, Name: "a", Platform: "anthropic", Available: true, FiveHour: sub2APIOutlookWindow(25, ptr(20.0), ptr(80.0), reset)},
		{ID: 2, Name: "b", Platform: "anthropic", Available: true, FiveHour: sub2APIOutlookWindow(50, ptr(20.0), nil, reset)},
		// Idle: no size of its own, so the median of 80 and 40.
		{ID: 3, Name: "c", Platform: "anthropic", Available: true, FiveHour: sub2APIOutlookWindow(0, ptr(0.0), nil, reset)},
		{ID: 4, Name: "d", Platform: "anthropic", Blocked: "rate_limited", BlockedTill: &cooling,
			FiveHour: sub2APIOutlookWindow(100, ptr(0.0), ptr(60.0), now.Add(-time.Minute))},
		{ID: 5, Name: "e", Platform: "anthropic", Blocked: "error", FiveHour: sub2APIOutlookWindow(10, ptr(5.0), ptr(50.0), reset)},
		{ID: 6, Name: "f", Platform: "anthropic", Available: true, NeedsReauth: true},
		{ID: 7, Name: "g", Platform: "openai", Available: true},
	}}

	pool, assumed, weekLimited, ok := sub2APIOutlookAccounts(snapshot, nowMS)
	assert.False(t, weekLimited)
	require.True(t, ok)
	assert.Equal(t, 4, pool.counted, "an errored or signed-out account adds nothing")
	assert.Equal(t, 1, assumed)
	assert.Zero(t, pool.unknown)
	byID := map[int]outlookAccount{}
	for _, account := range pool.accounts {
		byID[account.id] = account
	}
	assert.InDelta(t, 60.0, byID[1].five, 1e-9)
	assert.InDelta(t, 20.0, byID[2].five, 1e-9)
	assert.InDelta(t, 60.0, byID[3].fiveFull, 1e-9)
	// Its reading predates its reset: the window is full and waits for the
	// next request.
	assert.InDelta(t, 60.0, byID[4].five, 1e-9)
	assert.Zero(t, byID[4].fiveReset)
	assert.Equal(t, cooling.UnixMilli(), byID[4].readyMS)
	assert.InDelta(t, (80+40+60+60)*168.0/5, pool.weekCapacity, 1e-6)
}

func TestSub2APIOutlookWithoutAnySizeCountsAccountsUnknown(t *testing.T) {
	reset := sub2APIQuotaTestNow.Add(time.Hour)
	snapshot := &sub2APIQuotaSnapshot{Accounts: []sub2APIQuotaAccount{
		{ID: 1, Platform: "anthropic", Available: true, FiveHour: sub2APIOutlookWindow(0, nil, nil, reset)},
		{ID: 2, Platform: "anthropic", Available: true},
	}}
	pool, assumed, _, ok := sub2APIOutlookAccounts(snapshot, sub2APIQuotaTestNow.UnixMilli())
	require.True(t, ok)
	assert.Zero(t, pool.counted)
	assert.Zero(t, assumed)
	assert.Equal(t, 2, pool.unknown)
}

func TestSub2APIPoolOutlookIsBoundByFiveHourWindowsAlone(t *testing.T) {
	now := sub2APIQuotaTestNow
	reset := now.Add(time.Hour)
	snapshot := &sub2APIQuotaSnapshot{
		Accounts: []sub2APIQuotaAccount{
			{ID: 1, Name: "a", Platform: "anthropic", Available: true, FiveHour: sub2APIOutlookWindow(50, ptr(50.0), ptr(100.0), reset)},
			{ID: 2, Name: "b", Platform: "anthropic", Available: true, FiveHour: sub2APIOutlookWindow(0, ptr(0.0), ptr(100.0), reset)},
		},
	}
	// $60 an hour over the last day: above the $40 an hour two $100 windows
	// serve every 5 hours.
	for hour := 1; hour <= 24; hour++ {
		snapshot.Hours = append(snapshot.Hours, sub2APIPoolHour{Hour: now.Truncate(time.Hour).Add(-time.Duration(24-hour) * time.Hour), Platform: "anthropic", Spend: 60})
	}
	outlook := sub2APIPoolOutlook(snapshot, now.Truncate(time.Hour).Add(time.Hour), outlookDemand{profile: flatDemand()})
	require.NotNil(t, outlook)
	assert.Equal(t, "sub2api", outlook.Source)
	assert.False(t, outlook.WeekLimited)
	assert.InDelta(t, 40.0, outlook.SustainableUSDPerHour, 1e-9)
	assert.InDelta(t, 200.0, outlook.FiveHourCapacityUSD, 1e-9)
	for _, reset := range outlook.Resets {
		assert.Equal(t, "five_hour", reset.Window, "no weekly reset is invented")
	}

	var day *EngineOutlookModel
	for i := range outlook.Models {
		if outlook.Models[i].ID == OutlookLinearDay {
			day = &outlook.Models[i]
		}
	}
	require.NotNil(t, day)
	require.True(t, day.Available)
	assert.InDelta(t, 60.0, day.RateUSDPerHour, 1e-6)
	week := day.Windows[len(day.Windows)-1]
	assert.Greater(t, week.ShortUSD, 0.0, "demand above the 5-hour rate goes short")
	// Served over the week is the 5-hour windows' throughput, never a week.
	assert.InDelta(t, 40.0*168, week.ServedUSD, 40.0*6)
	require.Len(t, day.Additions, 1)
	addition := day.Additions[0]
	assert.Equal(t, sub2APIOutlookPlan, addition.Plan)
	assert.InDelta(t, 100.0, addition.FiveHourUSD, 1e-9)
	// $20 an hour short at $20 an hour per added account.
	assert.Equal(t, 1, addition.KeepUp)
	require.NotNil(t, addition.CoverWeek)
	assert.GreaterOrEqual(t, *addition.CoverWeek, 1)
}

func TestSub2APIDemandLevelFallsBackBeforeAWholeHour(t *testing.T) {
	beijing := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 8, 20, 0, 0, 0, beijing)
	snapshot := &sub2APIQuotaSnapshot{
		// Only the open hour read: no whole hour to rate.
		Hours: []sub2APIPoolHour{{Hour: now, Platform: "anthropic", Spend: 30}},
		Accounts: []sub2APIQuotaAccount{
			{Platform: "anthropic", Today: &sub2APIPoolDay{Cost: 100}, Daily: []sub2APIPoolDay{{Date: "2026-12-08", Cost: 100}}},
		},
	}
	burn, _, _, day := sub2APIDemandLevel(snapshot, now)
	assert.InDelta(t, 5.0, burn, 1e-9, "today's $100 over the 20 hours since Beijing midnight")
	assert.Zero(t, day, "the linear day model needs a day of hours")

	snapshot.Accounts[0].Daily = append([]sub2APIPoolDay{{Date: "2026-12-07", Cost: 240}}, snapshot.Accounts[0].Daily...)
	burn, _, _, _ = sub2APIDemandLevel(snapshot, now)
	assert.InDelta(t, 10.0, burn, 1e-9, "the latest whole day comes before today")

	// A day and a half of hours at $3, read half an hour into the open
	// hour, which holds $1.5 so far.
	at := now.Add(30 * time.Minute)
	snapshot.Hours = nil
	for back := 36; back >= 1; back-- {
		snapshot.Hours = append(snapshot.Hours, sub2APIPoolHour{Hour: now.Add(-time.Duration(back) * time.Hour), Platform: "anthropic", Spend: 3})
	}
	snapshot.Hours = append(snapshot.Hours, sub2APIPoolHour{Hour: now, Platform: "anthropic", Spend: 1.5})
	burn, hourUSD, halfDay, day := sub2APIDemandLevel(snapshot, at)
	assert.InDelta(t, 3.0, burn, 1e-9)
	assert.InDelta(t, 3.0, hourUSD, 1e-9, "the open half hour and the last half of the hour before")
	assert.InDelta(t, 36.0, halfDay, 1e-9)
	assert.InDelta(t, 72.0, day, 1e-9)
}

func TestSub2APIDemandLevelReadsUTCHoursFromALocalClock(t *testing.T) {
	// The collector's hours come back from JSON in UTC; the outlook reads
	// them at time.Now(), in the server's zone. Production read $0 here.
	beijing := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 11, 16, 30, 0, 0, beijing)
	snapshot := &sub2APIQuotaSnapshot{}
	for back := 24; back >= 0; back-- {
		hour := now.Truncate(time.Hour).Add(-time.Duration(back) * time.Hour).UTC()
		spend := 10.0
		if back == 0 {
			spend = 5 // half the open hour
		}
		snapshot.Hours = append(snapshot.Hours, sub2APIPoolHour{Hour: hour, Platform: "anthropic", Spend: spend})
	}
	burn, hourUSD, _, day := sub2APIDemandLevel(snapshot, now)
	assert.InDelta(t, 10.0, burn, 1e-9)
	assert.InDelta(t, 10.0, hourUSD, 1e-9)
	assert.InDelta(t, 240.0, day, 1e-9)
}

func TestSub2APIDemandLevelRatesOnlyTheUnbrokenHoursAfterAGap(t *testing.T) {
	beijing := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 11, 17, 30, 0, 0, beijing)
	open := now.Truncate(time.Hour)
	snapshot := &sub2APIQuotaSnapshot{
		Hours: []sub2APIPoolHour{
			// A day back, then nothing read for 20 hours.
			{Hour: open.Add(-30 * time.Hour), Platform: "anthropic", Spend: 1},
			{Hour: open.Add(-24 * time.Hour), Platform: "anthropic", Spend: 1},
			{Hour: open.Add(-2 * time.Hour), Platform: "anthropic", Spend: 100},
			{Hour: open.Add(-time.Hour), Platform: "anthropic", Spend: 100},
			{Hour: open, Platform: "anthropic", Spend: 50},
		},
		Accounts: []sub2APIQuotaAccount{{Platform: "anthropic", Today: &sub2APIPoolDay{Cost: 300}}},
	}
	burn, hourUSD, halfDay, day := sub2APIDemandLevel(snapshot, now)
	assert.InDelta(t, 100.0, burn, 1e-9, "$250 over the two and a half hours read without a gap")
	assert.InDelta(t, 100.0, hourUSD, 1e-9)
	assert.InDelta(t, 1200.0, halfDay, 1e-9)
	assert.InDelta(t, 2400.0, day, 1e-9)
}

func TestSub2APIPoolOutlookIsBoundByAReportedSevenDayWindow(t *testing.T) {
	now := sub2APIQuotaTestNow
	reset := now.Add(time.Hour)
	weekReset := now.Add(72 * time.Hour)
	snapshot := &sub2APIQuotaSnapshot{
		Accounts: []sub2APIQuotaAccount{
			{ID: 1, Name: "a", Platform: "anthropic", Available: true,
				FiveHour: sub2APIOutlookWindow(50, ptr(50.0), ptr(100.0), reset),
				SevenDay: sub2APIOutlookWindow(40, ptr(320.0), ptr(800.0), weekReset)},
			{ID: 2, Name: "b", Platform: "anthropic", Available: true,
				FiveHour: sub2APIOutlookWindow(0, ptr(0.0), ptr(100.0), reset),
				SevenDay: sub2APIOutlookWindow(10, ptr(100.0), ptr(1000.0), weekReset)},
		},
	}
	pool, _, weekLimited, ok := sub2APIOutlookAccounts(snapshot, now.UnixMilli())
	require.True(t, ok)
	assert.True(t, weekLimited)
	assert.InDelta(t, 1800.0, pool.weekCapacity, 1e-9, "the weeks, not 33.6 five-hour windows each")
	byID := map[int]outlookAccount{}
	for _, account := range pool.accounts {
		byID[account.id] = account
	}
	assert.InDelta(t, 480.0, byID[1].week, 1e-9)
	assert.Equal(t, weekReset.UnixMilli(), byID[1].weekReset)

	for hour := 1; hour <= 24; hour++ {
		snapshot.Hours = append(snapshot.Hours, sub2APIPoolHour{Hour: now.Truncate(time.Hour).Add(-time.Duration(24-hour) * time.Hour), Platform: "anthropic", Spend: 30})
	}
	outlook := sub2APIPoolOutlook(snapshot, now.Truncate(time.Hour).Add(time.Hour), outlookDemand{profile: flatDemand()})
	require.NotNil(t, outlook)
	assert.True(t, outlook.WeekLimited)
	assert.InDelta(t, 1800.0/168, outlook.SustainableUSDPerHour, 1e-9)
	var day *EngineOutlookModel
	for i := range outlook.Models {
		if outlook.Models[i].ID == OutlookLinearDay {
			day = &outlook.Models[i]
		}
	}
	require.NotNil(t, day)
	week := day.Windows[len(day.Windows)-1]
	// $30 an hour for a week is $5,040; the two hold $1,380 now and refill
	// to $1,800 in three days.
	assert.Greater(t, week.ShortUSD, 1500.0)
	require.NotEmpty(t, day.Additions)
	assert.InDelta(t, 900.0, day.Additions[0].WeekUSD, 1e-9, "an added account brings the median week")
	assert.Greater(t, day.Additions[0].KeepUp, 0)
}
