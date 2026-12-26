package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sub2APIPoolTestWindow(utilization, cost float64, reset time.Time) *sub2APIQuotaWindow {
	return &sub2APIQuotaWindow{Utilization: utilization, ResetsAt: &reset, Cost: &cost}
}

func TestSub2APICalibrationDividesAddedCostByAddedUtilization(t *testing.T) {
	reset := sub2APIQuotaTestNow.Add(3 * time.Hour)
	// The window was already 40% used outside Sub2API when first read.
	first := sub2APIPoolTestWindow(40, 2, reset)
	calibrateSub2APIWindow(first, nil)
	assert.Nil(t, first.CapacityUSD, "a first reading measures nothing")
	require.NotNil(t, first.BaseUtilization)

	short := sub2APIPoolTestWindow(42, 3, reset.Add(30*time.Second))
	calibrateSub2APIWindow(short, first)
	assert.Nil(t, short.CapacityUSD, "two points may be rounding")
	assert.Equal(t, 40.0, *short.BaseUtilization, "a reset read a few seconds apart is the same window")

	measured := sub2APIPoolTestWindow(50, 12, reset)
	calibrateSub2APIWindow(measured, short)
	require.NotNil(t, measured.CapacityUSD)
	// $10 over 10 points, not $12 over 50: the outside 40% is not ours.
	assert.InDelta(t, 100.0, *measured.CapacityUSD, 1e-9)
	assert.Equal(t, "window", measured.CapacitySource)
	left, ok := measured.leftUSD(sub2APIQuotaTestNow)
	require.True(t, ok)
	assert.InDelta(t, 50.0, left, 1e-9)
}

func TestSub2APICalibrationCarriesTheLastWindowUntilTheNextMeasures(t *testing.T) {
	reset := sub2APIQuotaTestNow.Add(time.Hour)
	old := sub2APIPoolTestWindow(10, 0, reset)
	calibrateSub2APIWindow(old, nil)
	old = func() *sub2APIQuotaWindow {
		w := sub2APIPoolTestWindow(30, 40, reset)
		calibrateSub2APIWindow(w, old)
		return w
	}()
	require.InDelta(t, 200.0, *old.CapacityUSD, 1e-9)

	next := sub2APIPoolTestWindow(1, 1, reset.Add(5*time.Hour))
	calibrateSub2APIWindow(next, old)
	require.NotNil(t, next.CapacityUSD)
	assert.InDelta(t, 200.0, *next.CapacityUSD, 1e-9)
	assert.Equal(t, "earlier", next.CapacitySource)
	assert.Equal(t, 1.0, *next.BaseUtilization, "a new window starts its own baseline")

	still := sub2APIPoolTestWindow(2, 2, reset.Add(5*time.Hour))
	calibrateSub2APIWindow(still, next)
	assert.Equal(t, "earlier", still.CapacitySource, "the fallback lasts the whole window")
	assert.InDelta(t, 200.0, *still.CapacityUSD, 1e-9)
}

func TestSub2APICalibrationWithoutCostKeepsUtilizationOnly(t *testing.T) {
	reset := sub2APIQuotaTestNow.Add(time.Hour)
	window := &sub2APIQuotaWindow{Utilization: 30, ResetsAt: &reset}
	calibrateSub2APIWindow(window, nil)
	assert.Nil(t, window.CapacityUSD)
	_, ok := window.leftUSD(sub2APIQuotaTestNow)
	assert.False(t, ok, "no capacity means no dollars left, not zero")
}

func TestSub2APILeftCountsAPassedResetAsFull(t *testing.T) {
	capacity := 80.0
	past := sub2APIQuotaTestNow.Add(-time.Minute)
	window := &sub2APIQuotaWindow{Utilization: 100, ResetsAt: &past, CapacityUSD: &capacity}
	left, ok := window.leftUSD(sub2APIQuotaTestNow)
	require.True(t, ok)
	assert.Equal(t, 80.0, left)
}

func TestSub2APIBlockedNamesTheReasonAndItsEnd(t *testing.T) {
	soon := sub2APIQuotaTestNow.Add(10 * time.Minute)
	past := sub2APIQuotaTestNow.Add(-time.Minute)
	expired := sub2APIQuotaTestNow.Add(-time.Hour).Unix()
	for _, tc := range []struct {
		name    string
		account sub2APIInventoryAccount
		reason  string
		until   *time.Time
	}{
		{"active", sub2APIInventoryAccount{Status: "active", Schedulable: true, RateLimit: &past}, "", nil},
		{"error", sub2APIInventoryAccount{Status: "error", Schedulable: true}, "error", nil},
		{"disabled", sub2APIInventoryAccount{Status: "inactive", Schedulable: true}, "disabled", nil},
		{"paused", sub2APIInventoryAccount{Status: "active"}, "unschedulable", nil},
		{"expired", sub2APIInventoryAccount{Status: "active", Schedulable: true, ExpiresAt: &expired}, "expired", nil},
		{"rate limited", sub2APIInventoryAccount{Status: "active", Schedulable: true, RateLimit: &soon}, "rate_limited", &soon},
		{"overloaded", sub2APIInventoryAccount{Status: "active", Schedulable: true, Overload: &soon}, "overloaded", &soon},
		{"cooling", sub2APIInventoryAccount{Status: "active", Schedulable: true, TemporaryBan: &soon}, "cooling", &soon},
	} {
		reason, until := tc.account.blocked(sub2APIQuotaTestNow)
		assert.Equal(t, tc.reason, reason, tc.name)
		assert.Equal(t, tc.until, until, tc.name)
		assert.Equal(t, tc.reason == "", tc.account.available(sub2APIQuotaTestNow), tc.name)
	}
}

func TestSub2APISpendCreditsTodaysAddedCostToTheHour(t *testing.T) {
	now := sub2APIQuotaTestNow.Add(20 * time.Minute)
	hour := now.Truncate(time.Hour)
	capacity := 100.0
	reset := now.Add(2 * time.Hour)
	previous := &sub2APIQuotaSnapshot{
		Accounts: []sub2APIQuotaAccount{
			{ID: 1, Platform: "anthropic", Today: &sub2APIPoolDay{Requests: 10, Cost: 4}, Spend: []sub2APIPoolSpend{
				{Hour: hour.Add(-25 * time.Hour), Cost: 9}, {Hour: hour, Cost: 1},
			}},
			{ID: 2, Platform: "anthropic", Today: &sub2APIPoolDay{Requests: 50, Cost: 30}},
		},
		Hours: []sub2APIPoolHour{
			{Hour: hour.Add(-200 * time.Hour), Platform: "anthropic", Spend: 7},
			{Hour: hour.Add(-time.Hour), Platform: "anthropic", Spend: 5},
			{Hour: hour, Platform: "anthropic", Spend: 1},
		},
	}
	prior := map[int64]sub2APIQuotaAccount{1: previous.Accounts[0], 2: previous.Accounts[1]}
	snapshot := &sub2APIQuotaSnapshot{Accounts: []sub2APIQuotaAccount{
		{ID: 1, Platform: "anthropic", Available: true, Today: &sub2APIPoolDay{Requests: 12, Cost: 6.5},
			FiveHour: &sub2APIQuotaWindow{Utilization: 25, ResetsAt: &reset, CapacityUSD: &capacity}},
		// A new Sub2API day: its cost so far is all new.
		{ID: 2, Platform: "anthropic", Today: &sub2APIPoolDay{Requests: 3, Cost: 2}},
		{ID: 3, Platform: "openai", Available: true},
	}}

	addSub2APISpend(now, snapshot, previous, prior)

	first := snapshot.Accounts[0]
	require.Len(t, first.Spend, 1, "a bucket older than a day drops")
	assert.InDelta(t, 3.5, first.Spend[0].Cost, 1e-9)
	assert.Equal(t, []sub2APIPoolSpend{{Hour: hour, Cost: 2}}, snapshot.Accounts[1].Spend)

	require.Len(t, snapshot.Hours, 3, "an hour past the week drops")
	assert.Equal(t, hour.Add(-time.Hour), snapshot.Hours[0].Hour)
	open := snapshot.Hours[1]
	assert.Equal(t, "anthropic", open.Platform)
	assert.InDelta(t, 1+2.5+2, open.Spend, 1e-9)
	assert.InDelta(t, 75.0, open.LeftUSD, 1e-9)
	assert.Equal(t, 1, open.LeftAccounts)
	assert.Equal(t, 2, open.Accounts)
	assert.Equal(t, 1, open.Available)
	assert.Equal(t, "openai", snapshot.Hours[2].Platform)
	assert.Zero(t, snapshot.Hours[2].Spend)
}

func TestSub2APIEnrichReadsStatsAndGroupsAndNamesWhatItCannotRead(t *testing.T) {
	reset := sub2APIQuotaTestNow.Add(2 * time.Hour)
	inventory := func(w http.ResponseWriter) {
		item := sub2APIQuotaTestInventoryItem(7, "anthropic", "oauth")
		item["group_ids"] = []int64{2}
		item["concurrency"] = 5
		item["current_concurrency"] = 2
		item["priority"] = 3
		writeSub2APIQuotaTestEnvelope(w, map[string]any{"items": []any{item}, "pages": 1})
	}
	usage := func(w http.ResponseWriter) {
		writeSub2APIQuotaTestEnvelope(w, map[string]any{
			"usage": map[string]any{"7": map[string]any{
				"updated_at": sub2APIQuotaTestNow,
				"five_hour": map[string]any{"utilization": 30.0, "resets_at": reset,
					"window_stats": map[string]any{"requests": 12, "cost": 5.5}},
				"seven_day_fable": map[string]any{"utilization": 8.0},
				"needs_reauth":    true,
			}},
			"errors": map[string]string{},
		})
	}

	t.Run("full", func(t *testing.T) {
		_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/admin/accounts":
				inventory(w)
			case "/api/v1/admin/accounts/usage/batch":
				usage(w)
			case "/api/v1/admin/accounts/today-stats/batch":
				writeSub2APIQuotaTestEnvelope(w, map[string]any{"stats": map[string]any{
					"7": map[string]any{"requests": 40, "tokens": 900, "cost": 9.5, "user_cost": 8, "upstream_errors": 2},
				}})
			case "/api/v1/admin/accounts/7/stats":
				assert.Equal(t, "days=14", r.URL.RawQuery)
				writeSub2APIQuotaTestEnvelope(w, map[string]any{"history": []any{
					map[string]any{"date": "2026-12-08", "requests": 40, "cost": 9.5},
					map[string]any{"date": "2026-12-07", "requests": 4, "cost": 1},
				}})
			case "/api/v1/admin/groups/all":
				writeSub2APIQuotaTestEnvelope(w, []any{map[string]any{"id": 2, "name": "Claude OAuth", "platform": "anthropic"}})
			case "/api/v1/admin/groups/capacity-summary":
				writeSub2APIQuotaTestEnvelope(w, []any{map[string]any{"group_id": 2, "concurrency_used": 3, "concurrency_max": 20}})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		})
		snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, nil)
		require.NoError(t, err)
		assert.Empty(t, snapshot.Missing)
		account := snapshot.Accounts[0]
		assert.Equal(t, []int64{2}, account.GroupIDs)
		assert.Equal(t, 5, account.Concurrency)
		assert.Equal(t, 2, account.CurrentConcurrency)
		assert.Equal(t, 3, account.Priority)
		assert.True(t, account.NeedsReauth)
		require.NotNil(t, account.FiveHour.Cost)
		assert.Equal(t, 5.5, *account.FiveHour.Cost)
		assert.Equal(t, int64(12), *account.FiveHour.Requests)
		require.NotNil(t, account.SevenDayFable)
		assert.Equal(t, 8.0, account.SevenDayFable.Utilization)
		require.NotNil(t, account.Today)
		assert.Equal(t, 9.5, account.Today.Cost)
		assert.Equal(t, int64(2), *account.Today.UpstreamErrors)
		require.Len(t, account.Daily, 2)
		assert.Equal(t, "2026-12-07", account.Daily[0].Date, "days run oldest first")
		require.Len(t, snapshot.Groups, 1)
		assert.Equal(t, "Claude OAuth", snapshot.Groups[0].Name)
		assert.Equal(t, 20, *snapshot.Groups[0].ConcurrencyMax)
		require.Len(t, snapshot.Hours, 1)
		assert.Equal(t, 1, snapshot.Hours[0].Accounts)
	})

	t.Run("usage only", func(t *testing.T) {
		_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/v1/admin/accounts":
				inventory(w)
			case "/api/v1/admin/accounts/usage/batch":
				usage(w)
			default:
				w.WriteHeader(http.StatusForbidden)
			}
		})
		snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, nil)
		require.NoError(t, err, "a credential without the optional permissions still collects")
		assert.Equal(t, []string{"stats", "groups"}, snapshot.Missing)
		assert.Nil(t, snapshot.Groups)
		assert.Nil(t, snapshot.Accounts[0].Today)
		assert.Nil(t, snapshot.Accounts[0].Daily)
		assert.Equal(t, 30.0, snapshot.Accounts[0].FiveHour.Utilization)
	})
}
