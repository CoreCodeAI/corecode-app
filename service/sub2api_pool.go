package service

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const (
	// A capacity is measured once the window has added this many points
	// since its first reading: two whole-percent readings round by up to 2.
	sub2APICalibrationPoints = 3.0
	// Readings of one window may report its reset a little apart.
	sub2APIResetTolerance = 2 * time.Minute
	sub2APIPoolDays       = 14
	sub2APIPoolHours      = 7 * 24
	sub2APIAccountHours   = 24
	sub2APIStatsWorkers   = 4
)

// sub2APIPoolDay is one day of an account's logged use in Sub2API's day.
type sub2APIPoolDay struct {
	Date           string  `json:"date,omitempty"`
	Requests       int64   `json:"requests"`
	Tokens         int64   `json:"tokens"`
	Cost           float64 `json:"cost"`
	UserCost       float64 `json:"user_cost"`
	UpstreamErrors *int64  `json:"upstream_errors,omitempty"`
}

type sub2APIPoolSpend struct {
	Hour time.Time `json:"hour"`
	Cost float64   `json:"cost"`
}

type sub2APIPoolGroup struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Platform        string `json:"platform"`
	ConcurrencyUsed *int   `json:"concurrency_used,omitempty"`
	ConcurrencyMax  *int   `json:"concurrency_max,omitempty"`
}

// sub2APIPoolHour is one platform's hour: the cost its accounts added, and
// the five-hour quota left at the hour's last collection.
type sub2APIPoolHour struct {
	Hour     time.Time `json:"hour"`
	Platform string    `json:"platform"`
	Spend    float64   `json:"spend"`
	// LeftUSD sums the accounts with a measured capacity, LeftAccounts of them.
	LeftUSD      float64 `json:"left_usd"`
	LeftAccounts int     `json:"left_accounts"`
	Available    int     `json:"available"`
	Accounts     int     `json:"accounts"`
}

// enrich adds what the optional reads give. A failed read leaves its figures
// absent and names itself in Missing; it never fails the collection.
func (c sub2APIQuotaClient) enrich(ctx context.Context, now time.Time, snapshot *sub2APIQuotaSnapshot, previous *sub2APIQuotaSnapshot, prior map[int64]sub2APIQuotaAccount) {
	snapshot.Missing = []string{}
	if err := c.readTodayStats(ctx, snapshot.Accounts); err != nil {
		snapshot.Missing = append(snapshot.Missing, "stats")
	} else {
		c.readDailyStats(ctx, snapshot.Accounts, prior)
	}
	groups, err := c.readGroups(ctx)
	if err != nil {
		snapshot.Missing = append(snapshot.Missing, "groups")
	}
	snapshot.Groups = groups
	for i := range snapshot.Accounts {
		account := &snapshot.Accounts[i]
		old, seen := prior[account.ID]
		var oldFive, oldSeven *sub2APIQuotaWindow
		if seen {
			oldFive, oldSeven = old.FiveHour, old.SevenDay
		}
		calibrateSub2APIWindow(account.FiveHour, oldFive)
		calibrateSub2APIWindow(account.SevenDay, oldSeven)
	}
	addSub2APISpend(now, snapshot, previous, prior)
}

func (c sub2APIQuotaClient) readTodayStats(ctx context.Context, accounts []sub2APIQuotaAccount) error {
	for start := 0; start < len(accounts); start += sub2APIQuotaBatch {
		batch := accounts[start:min(start+sub2APIQuotaBatch, len(accounts))]
		ids := make([]int64, len(batch))
		for i := range batch {
			ids[i] = batch[i].ID
		}
		body, _ := common.Marshal(struct {
			IDs []int64 `json:"account_ids"`
		}{IDs: ids})
		var data struct {
			Stats map[int64]sub2APIPoolDay `json:"stats"`
		}
		if err := c.request(ctx, "/today-stats/batch", body, &data); err != nil {
			return err
		}
		if data.Stats == nil {
			return fmt.Errorf("invalid Sub2API today stats")
		}
		for i := range batch {
			if day, ok := data.Stats[batch[i].ID]; ok {
				day := day
				batch[i].Today = &day
			}
		}
	}
	return nil
}

// readDailyStats reads each account's last two weeks. An account whose read
// fails keeps the days it had.
func (c sub2APIQuotaClient) readDailyStats(ctx context.Context, accounts []sub2APIQuotaAccount, prior map[int64]sub2APIQuotaAccount) {
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range sub2APIStatsWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				var data struct {
					History []sub2APIPoolDay `json:"history"`
				}
				err := c.request(ctx, fmt.Sprintf("/%d/stats?days=%d", accounts[i].ID, sub2APIPoolDays), nil, &data)
				if err != nil || data.History == nil {
					accounts[i].Daily = prior[accounts[i].ID].Daily
					continue
				}
				sort.SliceStable(data.History, func(a, b int) bool { return data.History[a].Date < data.History[b].Date })
				accounts[i].Daily = data.History
			}
		}()
	}
	for i := range accounts {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
}

func (c sub2APIQuotaClient) readGroups(ctx context.Context) ([]sub2APIPoolGroup, error) {
	var groups []sub2APIPoolGroup
	if err := c.admin(ctx, "/groups/all", nil, &groups); err != nil || groups == nil {
		return nil, fmt.Errorf("Sub2API groups unreadable")
	}
	var capacity []struct {
		GroupID int64 `json:"group_id"`
		Used    int   `json:"concurrency_used"`
		Max     int   `json:"concurrency_max"`
	}
	// Live concurrency needs groups.capacity.read; the names stand without it.
	if c.admin(ctx, "/groups/capacity-summary", nil, &capacity) == nil {
		for _, row := range capacity {
			for i := range groups {
				if groups[i].ID == row.GroupID {
					used, max := row.Used, row.Max
					groups[i].ConcurrencyUsed, groups[i].ConcurrencyMax = &used, &max
				}
			}
		}
	}
	return groups, nil
}

func sameSub2APIWindow(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	gap := a.Sub(*b)
	return gap <= sub2APIResetTolerance && gap >= -sub2APIResetTolerance
}

// calibrateSub2APIWindow measures what the window holds in logged cost: the
// cost logged since its first reading over the utilization added since. A
// window's utilization also counts use outside Sub2API, so dividing the whole
// cost by the whole reading would read a shared account as small. Until a
// window adds enough points, the last window's measurement carries over.
func calibrateSub2APIWindow(window, previous *sub2APIQuotaWindow) {
	if window == nil {
		return
	}
	same := previous != nil && sameSub2APIWindow(previous.ResetsAt, window.ResetsAt)
	// The fallback is the last window's figure, kept for as long as this
	// window has not measured its own.
	var earlier *float64
	if same {
		earlier = previous.EarlierCapacityUSD
	} else if previous != nil {
		earlier = previous.CapacityUSD
	}
	window.EarlierCapacityUSD = earlier
	window.CapacityUSD, window.CapacitySource = earlier, sourceOf(earlier, "earlier")
	if window.Cost == nil {
		return
	}
	if same && previous.BaseUtilization != nil && previous.BaseCost != nil &&
		window.Utilization >= *previous.BaseUtilization && *window.Cost >= *previous.BaseCost {
		window.BaseUtilization, window.BaseCost = previous.BaseUtilization, previous.BaseCost
	} else {
		utilization, cost := window.Utilization, *window.Cost
		window.BaseUtilization, window.BaseCost = &utilization, &cost
	}
	added := window.Utilization - *window.BaseUtilization
	if spent := *window.Cost - *window.BaseCost; added >= sub2APICalibrationPoints && spent > 0 {
		capacity := spent / added * 100
		window.CapacityUSD, window.CapacitySource = &capacity, "window"
	}
}

func sourceOf(value *float64, source string) string {
	if value == nil {
		return ""
	}
	return source
}

// leftUSD is the logged cost the window still holds: all of it once its
// reset has passed, since the reading predates the reset.
func (w *sub2APIQuotaWindow) leftUSD(now time.Time) (float64, bool) {
	if w == nil || w.CapacityUSD == nil {
		return 0, false
	}
	if w.ResetsAt != nil && !w.ResetsAt.After(now) {
		return *w.CapacityUSD, true
	}
	return *w.CapacityUSD * max(0, 100-w.Utilization) / 100, true
}

// addSub2APISpend credits the cost each account logged since the last
// collection to the current hour. Today's cost restarts at Sub2API's midnight;
// a fall in it starts a new day, whose cost so far all counts.
func addSub2APISpend(now time.Time, snapshot, previous *sub2APIQuotaSnapshot, prior map[int64]sub2APIQuotaAccount) {
	hour := now.Truncate(time.Hour)
	since := hour.Add(-sub2APIAccountHours * time.Hour)
	spend := map[string]float64{}
	for i := range snapshot.Accounts {
		account := &snapshot.Accounts[i]
		old := prior[account.ID]
		for _, bucket := range old.Spend {
			if bucket.Hour.After(since) {
				account.Spend = append(account.Spend, bucket)
			}
		}
		if account.Today == nil || old.Today == nil {
			continue
		}
		added := account.Today.Cost - old.Today.Cost
		if added < 0 || account.Today.Requests < old.Today.Requests {
			added = account.Today.Cost
		}
		if added <= 0 {
			continue
		}
		spend[account.Platform] += added
		if n := len(account.Spend); n > 0 && account.Spend[n-1].Hour.Equal(hour) {
			account.Spend[n-1].Cost += added
		} else {
			account.Spend = append(account.Spend, sub2APIPoolSpend{Hour: hour, Cost: added})
		}
	}

	current := map[string]*sub2APIPoolHour{}
	for _, account := range snapshot.Accounts {
		row := current[account.Platform]
		if row == nil {
			row = &sub2APIPoolHour{Hour: hour, Platform: account.Platform}
			current[account.Platform] = row
		}
		row.Accounts++
		if account.Available {
			row.Available++
		}
		if left, ok := account.FiveHour.leftUSD(now); ok {
			row.LeftUSD += left
			row.LeftAccounts++
		}
	}
	horizon := hour.Add(-sub2APIPoolHours * time.Hour)
	if previous != nil {
		for _, row := range previous.Hours {
			if !row.Hour.After(horizon) {
				continue
			}
			if row.Hour.Equal(hour) {
				if open := current[row.Platform]; open != nil {
					open.Spend += row.Spend
					continue
				}
			}
			snapshot.Hours = append(snapshot.Hours, row)
		}
	}
	platforms := make([]string, 0, len(current))
	for platform := range current {
		platforms = append(platforms, platform)
	}
	sort.Strings(platforms)
	for _, platform := range platforms {
		row := current[platform]
		row.Spend += spend[platform]
		snapshot.Hours = append(snapshot.Hours, *row)
	}
	if snapshot.Hours == nil {
		snapshot.Hours = []sub2APIPoolHour{}
	}
}
