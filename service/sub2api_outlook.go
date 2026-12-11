package service

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/model"
)

// sub2APIOutlookPlan names the account an addition stands for: one like
// the pool's median sized account, since Sub2API reads no plan without
// accounts.identity.read.
const (
	sub2APIOutlookPlan = "sub2api"
	sub2APIOutlookTier = "median"
)

// sub2APIWindowCapacity is what a five-hour window holds in Sub2API's logged
// cost: the size measured from the window's added utilization, else the
// estimate Sub2API's console shows, the window's cost over its whole
// reading. The estimate counts use outside Sub2API as none, so it reads
// small when there was some: it errs short, not long.
func sub2APIWindowCapacity(window *sub2APIQuotaWindow) (float64, bool) {
	if window == nil {
		return 0, false
	}
	if window.CapacityUSD != nil && *window.CapacityUSD > 0 {
		return *window.CapacityUSD, true
	}
	if window.Cost != nil && *window.Cost > 0 && window.Utilization > 0 {
		return *window.Cost / window.Utilization * 100, true
	}
	return 0, false
}

// sub2APIWeekFor stands in for a week an account does not have: more than
// its five-hour windows can let through over the horizon, so it never binds.
func sub2APIWeekFor(five float64) float64 {
	return five * (outlookHorizon.Hours()/outlookFiveHour.Hours() + 1)
}

// sub2APIOutlookAccounts reads the snapshot's Claude accounts as the
// projection runs them. weekLimited is true when any account reports a sized
// 7-day window; one that does not stands in a week that never binds. An account that is blocked for good adds no supply;
// one blocked until a time returns then. An account without a size is
// given the median of those with one, and counted as assumed; with no size
// anywhere it is unknown.
func sub2APIOutlookAccounts(snapshot *sub2APIQuotaSnapshot, nowMS int64) (result outlookPool, assumed int, weekLimited, ok bool) {
	type row struct {
		account  sub2APIQuotaAccount
		capacity float64
		sized    bool
	}
	var rows []row
	var sizes []float64
	for _, account := range snapshot.Accounts {
		if account.Platform != "anthropic" {
			continue
		}
		ok = true
		switch account.Blocked {
		case "error", "disabled", "unschedulable", "expired":
			continue
		}
		if account.NeedsReauth || account.Banned {
			continue
		}
		capacity, sized := sub2APIWindowCapacity(account.FiveHour)
		if sized {
			sizes = append(sizes, capacity)
		}
		rows = append(rows, row{account: account, capacity: capacity, sized: sized})
	}
	median := 0.0
	if len(sizes) > 0 {
		slices.Sort(sizes)
		middle := len(sizes) / 2
		median = sizes[middle]
		if len(sizes)%2 == 0 {
			median = (sizes[middle-1] + sizes[middle]) / 2
		}
	}
	for _, r := range rows {
		capacity := r.capacity
		if !r.sized {
			if median <= 0 {
				result.unknown++
				continue
			}
			capacity = median
			assumed++
		}
		account := outlookAccount{
			id: int(r.account.ID), label: r.account.Name,
			fiveLimited: true, five: capacity, fiveFull: capacity,
		}
		if window := r.account.FiveHour; window != nil {
			reset := int64(0)
			if window.ResetsAt != nil {
				reset = window.ResetsAt.UnixMilli()
			}
			if reset > nowMS {
				account.five = capacity * math.Max(0, 100-window.Utilization) / 100
				account.fiveReset = reset
			}
			// A reset that has passed left a full window that starts with the
			// next request, as an unread one does.
		}
		account.weekFull = sub2APIWeekFor(capacity)
		account.week = account.weekFull
		if week, weekSized := sub2APIWindowCapacity(r.account.SevenDay); weekSized {
			// The account reports a 7-day window: it binds as the engine's
			// weeks did, and its quota left is what it holds now.
			weekLimited = true
			account.weekFull, account.week = week, week
			if window := r.account.SevenDay; window.ResetsAt != nil && window.ResetsAt.UnixMilli() > nowMS {
				account.week = week * math.Max(0, 100-window.Utilization) / 100
				account.weekReset = window.ResetsAt.UnixMilli()
			}
		}
		if r.account.BlockedTill != nil && r.account.BlockedTill.UnixMilli() > nowMS {
			account.readyMS = r.account.BlockedTill.UnixMilli()
		}
		result.accounts = append(result.accounts, account)
		result.counted++
		result.fiveCapacity += capacity
		// What it serves in a week: its 5-hour windows' throughput, capped by
		// its 7-day window when it reports one.
		result.weekCapacity += math.Min(account.weekFull, capacity*outlookWeek.Hours()/outlookFiveHour.Hours())
	}
	return result, assumed, weekLimited, ok
}

// sub2APIDemandLevel is the Claude accounts' logged cost per hour over the
// last day, and the last hour's, 12 hours' and day's cost when the snapshot
// covers them. The collector's hours cover the day once it has run a day
// without a gap; until then the unbroken hours behind now stand in, at their
// own rate, then the latest whole Sub2API day, then today so far.
func sub2APIDemandLevel(snapshot *sub2APIQuotaSnapshot, now time.Time) (burn, hourUSD, halfDayUSD, dayUSD float64) {
	open := now.Truncate(time.Hour)
	// The open hour has run this share of itself; the hour a span reaches
	// back into counts for the rest.
	ran := now.Sub(open).Hours()
	// Keyed by unix seconds: a time.Time key also compares the location, and
	// the snapshot's hours come back from JSON in UTC while now is local.
	byHour := map[int64]float64{}
	for _, row := range snapshot.Hours {
		if row.Platform != "anthropic" {
			continue
		}
		byHour[row.Hour.Unix()] += row.Spend
	}
	at := func(back int) (float64, bool) {
		spend, found := byHour[open.Add(-time.Duration(back)*time.Hour).Unix()]
		return spend, found
	}
	span := func(hours int) float64 {
		total := 0.0
		for back := 0; back < hours; back++ {
			spend, _ := at(back)
			total += spend
		}
		spend, _ := at(hours)
		return total + spend*(1-ran)
	}
	// covered counts the whole hours behind the open one that the collector
	// read without a gap; a missing hour was not read, not idle. The open
	// hour may not have its first collection yet.
	covered := 0
	for covered < 24 {
		if _, found := at(covered + 1); !found {
			break
		}
		covered++
	}
	if covered >= 24 {
		hourUSD, halfDayUSD, dayUSD = span(1), span(12), span(24)
		return dayUSD / 24, hourUSD, halfDayUSD, dayUSD
	}
	if covered >= 1 {
		// The open hour and the unbroken hours before it, at their rate.
		total := 0.0
		for back := 0; back <= covered; back++ {
			spend, _ := at(back)
			total += spend
		}
		burn = total / (float64(covered) + ran)
		hourUSD = span(1)
		halfDayUSD = burn * 12
		if covered >= 12 {
			halfDayUSD = span(12)
		}
		return burn, hourUSD, halfDayUSD, burn * 24
	}
	// Sub2API's day is the relay's, Beijing time.
	beijing := time.FixedZone("CST", 8*3600)
	today := now.In(beijing).Format("2006-01-02")
	whole := map[string]float64{}
	todayCost := 0.0
	for _, account := range snapshot.Accounts {
		if account.Platform != "anthropic" {
			continue
		}
		if account.Today != nil {
			todayCost += account.Today.Cost
		}
		for _, daily := range account.Daily {
			if daily.Date != "" && daily.Date < today {
				whole[daily.Date] += daily.Cost
			}
		}
	}
	latest := ""
	for date := range whole {
		if date > latest {
			latest = date
		}
	}
	if latest != "" && whole[latest] > 0 {
		return whole[latest] / 24, 0, 0, 0
	}
	midnight := time.Date(now.In(beijing).Year(), now.In(beijing).Month(), now.In(beijing).Day(), 0, 0, 0, 0, beijing)
	return todayCost / math.Max(1, now.Sub(midnight).Hours()), 0, 0, 0
}

// sub2APIPoolOutlook runs the Sub2API Claude accounts forward under each
// demand model, in Sub2API's logged dollars. Nil without a Claude account.
func sub2APIPoolOutlook(snapshot *sub2APIQuotaSnapshot, now time.Time, demand outlookDemand) *EngineOutlook {
	nowMS := now.UnixMilli()
	accounts, assumed, weekLimited, ok := sub2APIOutlookAccounts(snapshot, nowMS)
	if !ok {
		return nil
	}
	demand.burn, demand.hourUSD, demand.halfDayUSD, demand.dayUSD = sub2APIDemandLevel(snapshot, now)
	pool := outlookPool{accounts: accounts.accounts, counted: accounts.counted, unknown: accounts.unknown,
		weekCapacity: accounts.weekCapacity, fiveCapacity: accounts.fiveCapacity, burn: demand.burn}
	var plans []outlookPlan
	if accounts.counted > 0 {
		five := make([]float64, 0, len(accounts.accounts))
		for _, account := range accounts.accounts {
			five = append(five, account.fiveFull)
		}
		slices.Sort(five)
		median := five[len(five)/2]
		if len(five)%2 == 0 {
			median = (five[len(five)/2-1] + five[len(five)/2]) / 2
		}
		plan := outlookPlan{plan: sub2APIOutlookPlan, tier: sub2APIOutlookTier,
			fiveUSD: median, weekUSD: median * outlookWeek.Hours() / outlookFiveHour.Hours(),
			measured: accounts.counted - assumed, weekless: true}
		if weekLimited {
			// An added account like the median one, week included.
			weeks := make([]float64, 0, len(accounts.accounts))
			for _, account := range accounts.accounts {
				weeks = append(weeks, account.weekFull)
			}
			slices.Sort(weeks)
			week := weeks[len(weeks)/2]
			if len(weeks)%2 == 0 {
				week = (weeks[len(weeks)/2-1] + weeks[len(weeks)/2]) / 2
			}
			plan.weekUSD = math.Min(week, plan.weekUSD)
			plan.weekless = false
		}
		plans = []outlookPlan{plan}
	}
	outlook := projectPool(pool, nowMS, demand, plans)
	outlook.Channel = "claude"
	outlook.Source = "sub2api"
	outlook.WeekLimited = weekLimited
	outlook.Assumed = assumed
	return outlook
}

// readSub2APIPoolOutlook builds the outlook from the collector's shared
// snapshot; it never calls Sub2API itself.
func readSub2APIPoolOutlook(empty EngineOutlook) EngineOutlook {
	empty.Source = "sub2api"
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	view, err := ReadSub2APIQuota(ctx)
	empty.Configured = view.Configured
	if err != nil || view.Snapshot == nil {
		if empty.Configured {
			empty.Error = "no Sub2API snapshot has been collected"
		}
		return empty
	}
	now := time.Now()
	empty.ObservedAt = view.Snapshot.CollectedAt.UnixMilli()
	var demand outlookDemand
	demand.profile, demand.series, demand.firstHour = vendorDemandHistory(model.VendorClaude, now)
	outlook := sub2APIPoolOutlook(view.Snapshot, now, demand)
	if outlook == nil {
		return empty
	}
	outlook.ObservedAt = empty.ObservedAt
	return *outlook
}
