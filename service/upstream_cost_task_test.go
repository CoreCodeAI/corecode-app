package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// upstreamStub answers as a Sub2API site (/v1/usage) or as a new-api site
// (/api/log/token and /api/status) and counts the usage reads it gets. Its
// day answers are the test's to change.
type upstreamStub struct {
	mu         sync.Mutex
	key        string
	total      string            // usage.total.actual_cost, as JSON
	stats      map[string]string // start_date -> model_stats, as JSON
	raw        string            // when set, /v1/usage answers this body
	newAPIBody string            // when set, /api/log/token answers this body
	usageHits  int
	meter      string // when set, the billing usage endpoint answers this counter
	meterHits  int
	refuse     int // when set, /api/log/token answers this status
	logHits    int
}

func (s *upstreamStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "Bearer "+s.key {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	if r.URL.Path == "/api/log/token" {
		s.logHits++
	}
	if s.refuse != 0 && r.URL.Path == "/api/log/token" {
		http.Error(w, `{"error":"rate limited"}`, s.refuse)
		return
	}
	switch {
	case r.URL.Path == "/api/log/token" && s.newAPIBody != "":
		fmt.Fprint(w, s.newAPIBody)
	case r.URL.Path == "/api/status" && s.newAPIBody != "":
		fmt.Fprint(w, `{"success":true,"data":{"quota_per_unit":500000}}`)
	case r.URL.Path == "/v1/dashboard/billing/usage":
		s.meterHits++
		if s.meter == "" {
			http.Error(w, `{"error":"no counter"}`, http.StatusNotFound)
			return
		}
		fmt.Fprint(w, `{"object":"list","total_usage":`+s.meter+`}`)
	case r.URL.Path == "/v1/usage":
		s.usageHits++
		if s.raw != "" {
			fmt.Fprint(w, s.raw)
			return
		}
		body := `{"mode":"quota_limited","usage":{"total":{"actual_cost":` + s.total + `}}`
		if stats, ok := s.stats[r.URL.Query().Get("start_date")]; ok {
			body += `,"model_stats":` + stats
		}
		fmt.Fprint(w, body+"}")
	default:
		http.Error(w, "<html>not an api</html>", http.StatusNotFound)
	}
}

func (s *upstreamStub) hits() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usageHits
}

func (s *upstreamStub) meters() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.meterHits
}

func (s *upstreamStub) logs() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logHits
}

func setupUpstreamBillTestDB(t *testing.T) {
	t.Helper()
	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&model.UpstreamBillDay{}, &model.UpstreamCost{}, &model.UpstreamMeterRead{}))
	model.DB = db
	// A read in an earlier test must not hold this one's off.
	upstreamBillNext = map[int]time.Time{}
	upstreamMeterNext = map[int]time.Time{}
	upstreamCostSkip = map[int]time.Time{}
	upstreamCostRead = map[int]upstreamCostMark{}
	t.Cleanup(func() { model.DB = previousDB })
}

// The stubs' days are the UTC+8 days of this instant: 2026-11-14 in Beijing.
var billNow = time.Date(2026, 11, 14, 4, 0, 0, 0, time.UTC)

const (
	billToday     = "2026-11-14"
	billYesterday = "2026-11-13"
)

func billChannel(id int, base string, key string, models string) *model.Channel {
	return &model.Channel{Id: id, Key: key, BaseURL: &base, Models: models, Type: 1}
}

func billRows(t *testing.T, channelID int) []model.UpstreamBillDay {
	t.Helper()
	var rows []model.UpstreamBillDay
	require.NoError(t, model.DB.Where("channel_id = ?", channelID).Order("day_start DESC, model_name").Find(&rows).Error)
	return rows
}

func dayRows(t *testing.T, channelID int, dayStart int64) []model.UpstreamBillDay {
	t.Helper()
	var rows []model.UpstreamBillDay
	require.NoError(t, model.DB.Where("channel_id = ? AND day_start = ?", channelID, dayStart).Order("model_name").Find(&rows).Error)
	return rows
}

// A channel created five days ago is asked for its own days, not for ninety.
func TestSub2APIBillBackfillStopsAtTheChannelsCreation(t *testing.T) {
	setupUpstreamBillTestDB(t)
	stub := &upstreamStub{key: "sk-new", total: "10", stats: map[string]string{
		billToday: `[{"model":"image-a","requests":3,"cost":2.4,"actual_cost":2}]`,
	}}
	server := httptest.NewServer(stub)
	defer server.Close()
	channel := billChannel(8, server.URL, "sk-new", "image-a")
	channel.CreatedTime = billNow.Add(-5 * 24 * time.Hour).Unix()
	owners := newBillOwners([]*model.Channel{channel})

	require.NoError(t, syncSub2APIBills(context.Background(), server.Client(), channel, owners, billNow))
	first := stub.hits()
	assert.GreaterOrEqual(t, first, 6, "every day since the channel was created")
	assert.LessOrEqual(t, first, 8, "and no more than a day or two before it")

	require.NoError(t, syncSub2APIBills(context.Background(), server.Client(), channel, owners, billNow.Add(16*time.Minute)))
	assert.Equal(t, first+3, stub.hits(), "the bill reaches back to the creation, so later reads refresh three days")
}

func TestSub2APIBillBackfillsThenRefreshesDays(t *testing.T) {
	setupUpstreamBillTestDB(t)
	stub := &upstreamStub{key: "sk-shared", total: "10", stats: map[string]string{
		billToday:     `[{"model":"image-a","requests":3,"cost":2.4,"actual_cost":2},{"model":"image-b","requests":1,"cost":0.6,"actual_cost":0.5}]`,
		billYesterday: `[{"model":"image-a","requests":1,"cost":1,"actual_cost":1}]`,
	}}
	server := httptest.NewServer(stub)
	defer server.Close()
	channel := billChannel(8, server.URL, "sk-shared", "image-a,image-b")
	owners := newBillOwners([]*model.Channel{channel})

	// The first read backfills 90 days: 3 model rows, and a row with no model
	// for each of the 88 days without billing.
	require.NoError(t, syncSub2APIBills(context.Background(), server.Client(), channel, owners, billNow))
	assert.Equal(t, 90, stub.hits())
	rows := billRows(t, 8)
	require.Len(t, rows, 91)
	today := rows[0]
	assert.Equal(t, "image-a", today.ModelName)
	assert.EqualValues(t, 3, today.Requests)
	assert.InDelta(t, 2, today.CostUSD, 1e-9, "actual_cost is what the key paid")
	assert.InDelta(t, 2.4, today.StandardCostUSD, 1e-9, "cost is kept beside it")

	// A later read asks for the last three days only, and writes the same rows.
	later := billNow.Add(16 * time.Minute)
	require.NoError(t, syncSub2APIBills(context.Background(), server.Client(), channel, owners, later))
	assert.Equal(t, 93, stub.hits())
	assert.Len(t, billRows(t, 8), 91, "a read again stores no row twice")

	// The upstream lowers today's image-a: the stored figure follows.
	stub.stats[billToday] = `[{"model":"image-a","requests":3,"cost":1.2,"actual_cost":1.5},{"model":"image-b","requests":1,"cost":0.6,"actual_cost":0.5}]`
	require.NoError(t, syncSub2APIBills(context.Background(), server.Client(), channel, owners, later.Add(16*time.Minute)))
	assert.InDelta(t, 1.5, dayRows(t, 8, billNowDay(0))[0].CostUSD, 1e-9, "a lowered day is corrected")
	assert.InDelta(t, 1, dayRows(t, 8, billNowDay(1))[0].CostUSD, 1e-9, "a day not read again keeps its figure")

	// A day the upstream no longer reports keeps its read, with no model.
	delete(stub.stats, billYesterday)
	require.NoError(t, syncSub2APIBills(context.Background(), server.Client(), channel, owners, later.Add(32*time.Minute)))
	yesterday := dayRows(t, 8, billNowDay(1))
	require.Len(t, yesterday, 1)
	assert.Empty(t, yesterday[0].ModelName, "the day stays read, with no model")
	assert.Zero(t, yesterday[0].CostUSD)

	// Inside the spacing a channel is not read again.
	hits := stub.hits()
	require.NoError(t, syncSub2APIBills(context.Background(), server.Client(), channel, owners, later.Add(33*time.Minute)))
	assert.Equal(t, hits, stub.hits())
}

// billNowDay is the UTC+8 day start that is n days before billNow's day.
func billNowDay(n int) int64 {
	local := billNow.Unix() + model.UpstreamBillDayOffset
	today := local - local%86400 - model.UpstreamBillDayOffset
	return today - int64(n)*86400
}

func TestSub2APIBillStoresNothingForAnUnexpectedAnswer(t *testing.T) {
	setupUpstreamBillTestDB(t)
	stub := &upstreamStub{key: "sk-shared", total: "10", stats: map[string]string{
		billToday: `[{"model":"image-a","requests":1,"cost":1,"actual_cost":1}]`,
	}}
	server := httptest.NewServer(stub)
	defer server.Close()
	channel := billChannel(9, server.URL, "sk-shared", "image-a")
	owners := newBillOwners([]*model.Channel{channel})

	for name, raw := range map[string]string{
		"a page instead of JSON":       `<html>login</html>`,
		"no mode":                      `{"usage":{"total":{"actual_cost":10}}}`,
		"a total that is not a number": `{"mode":"unrestricted","usage":{"total":{"actual_cost":"10"}}}`,
		"a model row without requests": `{"mode":"unrestricted","usage":{"total":{"actual_cost":10}},"model_stats":[{"model":"image-a","cost":1,"actual_cost":1}]}`,
		"a day above the key's total":  `{"mode":"unrestricted","usage":{"total":{"actual_cost":0.5}},"model_stats":[{"model":"image-a","requests":1,"cost":1,"actual_cost":1}]}`,
		"a negative model cost":        `{"mode":"unrestricted","usage":{"total":{"actual_cost":10}},"model_stats":[{"model":"image-a","requests":1,"cost":1,"actual_cost":-1}]}`,
	} {
		stub.raw = raw
		err := syncSub2APIBills(context.Background(), server.Client(), channel, owners, billNow)
		assert.Error(t, err, name)
		assert.Empty(t, billRows(t, 9), name)
	}
}

func TestSharedSub2APIKeyIsCountedOnce(t *testing.T) {
	setupUpstreamBillTestDB(t)
	stub := &upstreamStub{key: "sk-shared", total: "3", stats: map[string]string{
		billToday: `[{"model":"image-a","requests":2,"cost":2,"actual_cost":2},{"model":"image-b","requests":1,"cost":0.5,"actual_cost":0.5}]`,
	}}
	server := httptest.NewServer(stub)
	defer server.Close()
	first := billChannel(3, server.URL, "sk-shared", "image-a")
	second := billChannel(4, server.URL, "sk-shared", "image-b")
	channels := []*model.Channel{first, second}
	owners := newBillOwners(channels)

	assert.Equal(t, 3, owners("sk-shared", "image-a"), "the channel serving the model owns it")
	assert.Equal(t, 4, owners("sk-shared", "image-b"))
	assert.Equal(t, 3, owners("sk-shared", "unlisted"), "a model no channel serves goes to the lowest channel holding the key")

	require.NoError(t, syncSub2APIBills(context.Background(), server.Client(), first, owners, billNow))
	require.NoError(t, syncSub2APIBills(context.Background(), server.Client(), second, owners, billNow))
	var total float64
	for _, id := range []int{3, 4} {
		for _, row := range dayRows(t, id, billNowDay(0)) {
			total += row.CostUSD
		}
	}
	assert.InDelta(t, 2.5, total, 1e-9, "the key's day is counted once, not once per channel")
}

func TestNewAPIBillPathIsUnchanged(t *testing.T) {
	setupUpstreamBillTestDB(t)
	stub := &upstreamStub{key: "sk-new", newAPIBody: `{"success":true,"message":"","data":[` +
		`{"created_at":1759248100,"type":2,"model_name":"gpt-x","quota":500000,"request_id":"req-1","group":"GPT","other":"{\"group_ratio\":0.5}"}]}`}
	server := httptest.NewServer(stub)
	defer server.Close()
	channel := billChannel(12, server.URL, "sk-new", "gpt-x")
	owners := newBillOwners([]*model.Channel{channel})

	added, err := syncUpstreamChannel(context.Background(), channel, owners, billNow)
	require.NoError(t, err)
	assert.EqualValues(t, 1, added, "the request-level read stores the request")
	assert.Zero(t, stub.hits(), "a new-api site is never asked for Sub2API usage")
	assert.Empty(t, billRows(t, 12))
	var costs []model.UpstreamCost
	require.NoError(t, model.DB.Find(&costs).Error)
	require.Len(t, costs, 1)
	assert.Equal(t, "req-1", costs[0].RequestId)
}

// A site that reports only a cumulative spend counter is charged from it: the
// counter's dollars are stored for the one channel that owns the key.
func TestMeterReadStoresTheCounterForTheOwner(t *testing.T) {
	setupUpstreamBillTestDB(t)
	stub := &upstreamStub{key: "sk-shared", meter: "310824.2962"}
	server := httptest.NewServer(stub)
	defer server.Close()
	first := billChannel(3, server.URL, "sk-shared", "claude-x")
	second := billChannel(4, server.URL, "sk-shared", "claude-x")
	owners := newMeterOwners([]*model.Channel{first, second})

	require.NoError(t, syncUpstreamMeter(context.Background(), first, owners, billNow))
	require.NoError(t, syncUpstreamMeter(context.Background(), second, owners, billNow))

	var rows []model.UpstreamMeterRead
	require.NoError(t, model.DB.Order("channel_id").Find(&rows).Error)
	require.Len(t, rows, 1, "the key's counter is read once, not once per channel")
	assert.Equal(t, 3, rows[0].ChannelId)
	assert.InDelta(t, 3108.242962, rows[0].UsedUSD, 1e-9, "the counter is read in cents")
	assert.EqualValues(t, billNow.Unix(), rows[0].ReadAt)
}

// A site that answers no counter stores nothing and is left alone for six
// hours, so a site without one does not spend a request every tick.
func TestMeterReadFailureHoldsTheRetry(t *testing.T) {
	setupUpstreamBillTestDB(t)
	stub := &upstreamStub{key: "sk-none"}
	server := httptest.NewServer(stub)
	defer server.Close()
	channel := billChannel(25, server.URL, "sk-none", "claude-x")
	owners := newMeterOwners([]*model.Channel{channel})

	assert.Error(t, syncUpstreamMeter(context.Background(), channel, owners, billNow))
	var rows []model.UpstreamMeterRead
	require.NoError(t, model.DB.Find(&rows).Error)
	assert.Empty(t, rows)
	held := stub.meters()
	require.Equal(t, 1, held)

	require.NoError(t, syncUpstreamMeter(context.Background(), channel, owners, billNow.Add(time.Hour)))
	assert.Equal(t, held, stub.meters(), "a failed read is retried in six hours, not every tick")

	assert.Error(t, syncUpstreamMeter(context.Background(), channel, owners, billNow.Add(6*time.Hour)))
	assert.Equal(t, held+1, stub.meters(), "the retry runs once the hold is over")
}

// A rate limit is asked again in minutes, not held for six hours: a new-api
// site's log keeps only its newest requests, so a long hold loses them.
func TestRateLimitedLogReadIsRetriedSoon(t *testing.T) {
	setupUpstreamBillTestDB(t)
	stub := &upstreamStub{key: "sk-limited", refuse: http.StatusTooManyRequests}
	server := httptest.NewServer(stub)
	defer server.Close()
	channel := billChannel(23, server.URL, "sk-limited", "claude-x")

	_, err := syncUpstreamChannel(context.Background(), channel, newBillOwners([]*model.Channel{channel}), billNow)
	require.Error(t, err)
	assert.Equal(t, upstreamCostRetrySoon, upstreamRetryAfter(err), "a rate limit passes, so it is not held for six hours")
	assert.Equal(t, upstreamCostRetrySoon, upstreamRetryAfter(fmt.Errorf("wrapped: %w", upstreamStatus(http.StatusBadGateway))))
	assert.Equal(t, upstreamCostRetryAfter, upstreamRetryAfter(upstreamStatus(http.StatusNotFound)), "a site without the path keeps the long hold")
	assert.Equal(t, upstreamCostRetryAfter, upstreamRetryAfter(fmt.Errorf("no key")), "an error that is not an answer keeps the long hold")
}

// logReads runs the task's ticks over a stub site for the given time and
// returns the minutes at which it read the request log. spend is called before
// each tick; every other tick comes a second early, as a ticker's can.
func logReads(t *testing.T, stub *upstreamStub, span time.Duration, spend func(minute int, channel *model.Channel)) []int {
	t.Helper()
	setupUpstreamBillTestDB(t)
	server := httptest.NewServer(stub)
	defer server.Close()
	channel := billChannel(7, server.URL, stub.key, "gpt-x")
	minutes := []int{}
	for tick := 0; time.Duration(tick)*upstreamCostTickInterval < span; tick++ {
		minute := tick * int(upstreamCostTickInterval/time.Minute)
		spend(minute, channel)
		before := stub.logs()
		drift := -time.Duration(tick%2) * time.Second
		syncUpstreamChannels(context.Background(), []*model.Channel{channel}, billNow.Add(time.Duration(minute)*time.Minute+drift))
		if stub.logs() > before {
			minutes = append(minutes, minute)
		}
	}
	return minutes
}

func newAPIStub() *upstreamStub {
	return &upstreamStub{key: "sk-new", newAPIBody: `{"success":true,"message":"","data":[]}`}
}

// A new-api site allows an address 20 token queries in 20 minutes over all its
// keys, so a request log is read by what the channel spends, not every tick.
func TestRequestLogIsReadByWhatTheChannelSpends(t *testing.T) {
	busy := logReads(t, newAPIStub(), time.Hour, func(_ int, channel *model.Channel) { channel.UsedQuota += 100 })
	assert.Equal(t, []int{0, 15, 30, 45}, busy)

	idle := logReads(t, newAPIStub(), 3*time.Hour, func(int, *model.Channel) {})
	assert.Equal(t, []int{0, 60, 120}, idle)

	// A standby channel that takes over at minute 25 is read on that tick.
	standby := logReads(t, newAPIStub(), time.Hour, func(minute int, channel *model.Channel) {
		if minute >= 25 {
			channel.UsedQuota += 100
		}
	})
	assert.Equal(t, []int{0, 25, 40, 55}, standby)
}

// A refused read is not a read: it is asked again on the next tick.
func TestRefusedLogReadDoesNotWaitForTheInterval(t *testing.T) {
	stub := newAPIStub()
	stub.refuse = http.StatusTooManyRequests
	minutes := logReads(t, stub, 40*time.Minute, func(minute int, _ *model.Channel) {
		if minute == 15 {
			stub.mu.Lock()
			stub.refuse = 0
			stub.mu.Unlock()
		}
	})
	assert.Equal(t, []int{0, 5, 10, 15}, minutes)
}

// A Sub2API site answers no request log; its bill keeps its own interval.
func TestSub2APIBillIntervalIsUnchangedByTheLogInterval(t *testing.T) {
	setupUpstreamBillTestDB(t)
	stub := &upstreamStub{key: "sk-sub", total: "0"}
	server := httptest.NewServer(stub)
	defer server.Close()
	channel := billChannel(9, server.URL, "sk-sub", "claude-x")
	channel.CreatedTime = billNow.Unix()
	reads := 0
	for minute := 0; minute < 60; minute += 5 {
		before := stub.hits()
		syncUpstreamChannels(context.Background(), []*model.Channel{channel}, billNow.Add(time.Duration(minute)*time.Minute))
		if stub.hits() > before {
			reads++
		}
	}
	assert.Equal(t, 4, reads)
}
