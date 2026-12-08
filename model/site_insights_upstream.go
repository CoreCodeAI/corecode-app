package model

import (
	"cmp"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm/clause"
)

// CoreCode fork: the site insights' upstream view. It compares the channels
// requests went to: how many each served and failed, how fast, what
// customers paid on it, and what the upstream charged for it.

// InsightChannelHour is one channel's figures for one model in an hour, staff
// included. Requests counts the requests the channel served and Errors the
// attempts that failed on it, so a request that failed on one channel and
// was served by another counts once on each. Rescued counts the served
// requests that had failed elsewhere first; RescuedFrom maps each channel
// they failed on to a count. Quota is what customers were charged, staff left
// out. TTFT, Latency, Reasons and RescuedFrom are JSON.
type InsightChannelHour struct {
	HourStart    int64  `gorm:"primaryKey;autoIncrement:false"`
	ChannelId    int    `gorm:"primaryKey;autoIncrement:false"`
	ModelName    string `gorm:"primaryKey;type:varchar(191)"`
	Requests     int64  `gorm:"not null;default:0"`
	Errors       int64  `gorm:"not null;default:0"`
	Rescued      int64  `gorm:"not null;default:0"`
	Quota        int64  `gorm:"not null;default:0"`
	PromptTokens int64  `gorm:"not null;default:0"`
	CacheRead    int64  `gorm:"not null;default:0"`
	CacheWrite   int64  `gorm:"not null;default:0"`
	// InputTokens is the served requests' input: each log's uncached prompt
	// plus its cache reads and writes (logInputTokens). A version-7 hour reads 0.
	InputTokens      int64  `gorm:"not null;default:0"`
	CompletionTokens int64  `gorm:"not null;default:0"`
	TTFT             string `gorm:"column:ttft;type:text"`
	Latency          string `gorm:"type:text"`
	Reasons          string `gorm:"type:text"`
	RescuedFrom      string `gorm:"type:text"`
}

type insightChannelKey struct {
	channel int
	model   string
}

type insightChannel struct {
	row         InsightChannelHour
	ttft        histogram
	latency     histogram
	reasons     map[string]int64
	rescuedFrom map[string]int64
	// clientErrors counts the failed attempts the customer's request caused
	// (customerFault); rootRequests the served requests of staff. Both are
	// stored in Reasons under keys no reason can take, so they need no
	// column; an hour stored before them reads zero.
	clientErrors int64
	rootRequests int64
}

// Failure reasons kept per channel and model in an hour.
const insightChannelReasonsTopN = 10

const (
	channelCounterClientErrors = "\x00client_errors"
	channelCounterRootRequests = "\x00root_requests"
)

// customerFault reports a failed attempt the customer's request caused
// rather than the channel: a client error, except the upstream refusing the
// key or the account (401 to 403), not serving the model (404) and timing
// out (408), which are the channel's.
func customerFault(content string) bool {
	if classifyErrorLog(content) != ErrorClient {
		return false
	}
	switch logStatusCode(content) {
	case 401, 402, 403, 404, 408:
		return false
	}
	return true
}

func (h *insightHour) channelOf(channelID int, modelName string) *insightChannel {
	key := insightChannelKey{channelID, modelName}
	channel := h.channels[key]
	if channel == nil {
		channel = &insightChannel{
			row:         InsightChannelHour{HourStart: h.start, ChannelId: channelID, ModelName: modelName},
			ttft:        histogram{},
			latency:     histogram{},
			reasons:     map[string]int64{},
			rescuedFrom: map[string]int64{},
		}
		h.channels[key] = channel
	}
	return channel
}

func (c *insightChannel) addError(content string) {
	c.row.Errors++
	c.reasons[errorReason(content)]++
	if customerFault(content) {
		c.clientErrors++
	}
}

// addConsumption counts a served attempt; its charge goes in through
// insightHour.addQuota. A task log has no real duration and is left out of
// the histograms.
func (c *insightChannel) addConsumption(log insightLog, other logOtherFields, customer bool) {
	c.row.Requests++
	if !customer {
		c.rootRequests++
	}
	c.row.PromptTokens += int64(log.PromptTokens)
	c.row.CacheRead += other.CacheTokens
	c.row.CacheWrite += other.CacheCreationTokens
	if !other.IsTask {
		c.row.InputTokens += logInputTokens(log, other)
	}
	c.row.CompletionTokens += int64(log.CompletionTokens)
	if !other.IsTask {
		c.latency.add(int64(log.UseTime))
		if log.IsStream && other.Frt > 0 {
			c.ttft.add(int64(other.Frt))
		}
	}
	served := strconv.Itoa(log.ChannelId)
	failedOn := map[string]bool{}
	for _, id := range other.AdminInfo.UseChannel {
		if id != served && id != "" {
			failedOn[id] = true
		}
	}
	if len(failedOn) > 0 {
		c.row.Rescued++
		for id := range failedOn {
			c.rescuedFrom[id]++
		}
	}
}

func encodeCounts(counts map[string]int64) string {
	if len(counts) == 0 {
		return ""
	}
	data, err := common.Marshal(counts)
	if err != nil {
		return ""
	}
	return string(data)
}

func decodeCounts(data string) map[string]int64 {
	counts := map[string]int64{}
	if data != "" {
		_ = common.UnmarshalJsonStr(data, &counts)
	}
	return counts
}

func (c *insightChannel) encode() InsightChannelHour {
	row := c.row
	row.TTFT, row.Latency = c.ttft.encode(), c.latency.encode()
	reasons := maps.Clone(keepTop(c.reasons, insightChannelReasonsTopN))
	if c.clientErrors > 0 {
		reasons[channelCounterClientErrors] = c.clientErrors
	}
	if c.rootRequests > 0 {
		reasons[channelCounterRootRequests] = c.rootRequests
	}
	row.Reasons = encodeCounts(reasons)
	row.RescuedFrom = encodeCounts(c.rescuedFrom)
	return row
}

func decodeInsightChannel(row InsightChannelHour) *insightChannel {
	reasons := decodeCounts(row.Reasons)
	channel := &insightChannel{
		row:          row,
		ttft:         decodeHistogram(row.TTFT),
		latency:      decodeHistogram(row.Latency),
		reasons:      reasons,
		rescuedFrom:  decodeCounts(row.RescuedFrom),
		clientErrors: reasons[channelCounterClientErrors],
		rootRequests: reasons[channelCounterRootRequests],
	}
	delete(reasons, channelCounterClientErrors)
	delete(reasons, channelCounterRootRequests)
	return channel
}

// UpstreamCost is one request as an upstream new-api site billed it, read
// from that site's log of the channel's key. RequestId is the upstream's
// request id, which is the upstream_request_id of our log for the same
// request. Quota is in the upstream's units, QuotaPerUnit of them a dollar.
type UpstreamCost struct {
	ChannelId        int     `gorm:"primaryKey;autoIncrement:false"`
	RequestId        string  `gorm:"primaryKey;type:varchar(96)"`
	CreatedAt        int64   `gorm:"index;not null"`
	ModelName        string  `gorm:"type:varchar(191)"`
	Quota            int64   `gorm:"not null;default:0"`
	QuotaPerUnit     float64 `gorm:"not null;default:0"`
	PromptTokens     int64   `gorm:"not null;default:0"`
	CompletionTokens int64   `gorm:"not null;default:0"`
	GroupName        string  `gorm:"type:varchar(191)"`
	GroupRatio       float64 `gorm:"not null;default:0"`
}

// UpstreamCostRetentionDays bounds the stored upstream costs; the view reads
// at most InsightsMaxLogDays.
const UpstreamCostRetentionDays = InsightsMaxLogDays + 30

// SaveUpstreamCosts stores costs not stored yet and returns how many it
// added. The upstream's log overlaps between reads, so a known request is
// skipped.
func SaveUpstreamCosts(costs []UpstreamCost) (int64, error) {
	if len(costs) == 0 {
		return 0, nil
	}
	result := DB.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(costs, 200)
	return result.RowsAffected, result.Error
}

// PruneUpstreamCosts deletes costs older than the retention.
func PruneUpstreamCosts(now int64) error {
	return DB.Where("created_at < ?", now-UpstreamCostRetentionDays*86400).Delete(&UpstreamCost{}).Error
}

// UpstreamCostChannels returns the channels whose upstream cost can be read:
// enabled ones whose base URL names a public host. A channel served inside
// the deployment, such as the engine at http://gpt-load:3001, has no
// upstream bill to read.
func UpstreamCostChannels() ([]*Channel, error) {
	var channels []*Channel
	if err := DB.Where("status = ?", common.ChannelStatusEnabled).Find(&channels).Error; err != nil {
		return nil, err
	}
	return slices.DeleteFunc(channels, func(channel *Channel) bool {
		return !PublicUpstreamHost(channel.GetBaseURL())
	}), nil
}

// PublicUpstreamHost reports whether a base URL names a host on the public
// internet: http or https, a dotted name, not an address.
func PublicUpstreamHost(baseURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return false
	}
	host := parsed.Hostname()
	if host == "" || !strings.Contains(host, ".") || host == "localhost" {
		return false
	}
	return !strings.ContainsAny(host, ":") && !isNumericHost(host)
}

func isNumericHost(host string) bool {
	for _, part := range strings.Split(host, ".") {
		if _, err := strconv.Atoi(part); err != nil {
			return false
		}
	}
	return true
}

// UpstreamFeesOptionKey holds what a channel costs a month regardless of
// use, such as a subscription account, keyed by channel id, in US dollars.
const UpstreamFeesOptionKey = "UpstreamChannelFees"

var errInvalidUpstreamFee error = common.NewMessage("Invalid upstream fee")

// ReadUpstreamFees reads the option row itself, so a fee saved through one
// server counts at once on the other during a release.
func ReadUpstreamFees() (map[int]float64, error) {
	var option Option
	if err := DB.Where(commonKeyCol+" = ?", UpstreamFeesOptionKey).Limit(1).Find(&option).Error; err != nil {
		return nil, err
	}
	fees := map[int]float64{}
	if strings.TrimSpace(option.Value) == "" {
		return fees, nil
	}
	if err := common.UnmarshalJsonStr(option.Value, &fees); err != nil {
		return nil, err
	}
	return fees, nil
}

// SaveUpstreamFees replaces the monthly fees. A zero fee is dropped.
func SaveUpstreamFees(fees map[int]float64) error {
	kept := map[int]float64{}
	for id, fee := range fees {
		if id <= 0 || math.IsNaN(fee) || fee < 0 || fee > 1e7 {
			return errInvalidUpstreamFee
		}
		if fee > 0 {
			kept[id] = fee
		}
	}
	if len(kept) > 1000 {
		return errInvalidUpstreamFee
	}
	value, err := common.Marshal(kept)
	if err != nil {
		return err
	}
	return UpdateOption(UpstreamFeesOptionKey, string(value))
}

// Where a channel's cost comes from.
const (
	UpstreamCostSourceUpstream = "upstream"
	UpstreamCostSourceFee      = "fee"
	UpstreamCostSourceNone     = "none"
)

// The granularity of an upstream bill: a request-level read of a new-api
// site, or day totals read from a Sub2API site and spread over its hours by
// revenue (UpstreamBillDay).
const (
	UpstreamCostGranularityRequest = "request"
	UpstreamCostGranularityDay     = "day"
)

// UpstreamCostGranularityMeter is a cost read from an upstream's cumulative
// spend counter rather than from its bill: it has no request and no model, so
// it is the counter's rise over the range.
const UpstreamCostGranularityMeter = "meter"

// meterRise is one rise of a channel's spend counter, and the reading that
// ended it.
type meterRise struct {
	channel int
	day     int64
	read    int64
}

// meterTotal is what a channel's counter spent over the range, when it was
// last read, and the first reading inside the range when the counter had none
// before it started. That first reading is where the cost begins, so the
// range's earlier days carry revenue with no cost.
type meterTotal struct {
	spent float64
	read  int64
	since int64
}

// meterSpend charges the rise between two readings of a channel's counter to
// the day the later reading falls on, in the reader's own currency. The last
// reading before the range is the baseline; a channel first seen inside the
// range has only that first reading as its baseline, so the counter's earlier
// history is dropped rather than charged to one day, and that reading is
// returned as where the channel's cost starts. A counter that fell, as a
// replaced account's does, charges only its rises.
//
// A channel created inside the range is the exception: nothing was spent under
// it before the range, so its first reading is all inside the range and is
// charged as it stands. created holds each channel's creation, so a channel
// whose key was opened before it is still read as starting at its first
// reading.
func meterSpend(r InsightsRange, reads []UpstreamMeterRead, created map[int]int64) (map[meterRise]float64, map[int]int64) {
	spent := map[meterRise]float64{}
	since := map[int]int64{}
	last := map[int]float64{}
	seen := map[int]bool{}
	for _, read := range reads {
		if read.ReadAt >= r.End {
			continue
		}
		if read.ReadAt < r.Start {
			last[read.ChannelId] = read.UsedUSD
			seen[read.ChannelId] = true
			continue
		}
		if !seen[read.ChannelId] {
			seen[read.ChannelId] = true
			last[read.ChannelId] = read.UsedUSD
			if at, ok := created[read.ChannelId]; ok && at >= r.Start {
				spent[meterRise{channel: read.ChannelId, day: r.DayStart(read.ReadAt), read: read.ReadAt}] += read.UsedUSD
				continue
			}
			since[read.ChannelId] = read.ReadAt
			continue
		}
		if rise := read.UsedUSD - last[read.ChannelId]; rise > 0 {
			spent[meterRise{channel: read.ChannelId, day: r.DayStart(read.ReadAt), read: read.ReadAt}] += rise
		}
		last[read.ChannelId] = read.UsedUSD
	}
	return spent, since
}

// UpstreamChannel is one channel over the range. Attempts are Requests plus
// Errors; ClientErrors is the part of Errors the customers' requests caused
// (customerFault), and FailureRate is the rest of Errors over the attempts.
// CustomerRequests is Requests without staff's. RevenueUSD is what customers
// were charged for the requests it served. CostUSD is the upstream's bill for
// the range when the upstream's log is read (CostSource "upstream"), else the
// monthly fee spread over the range ("fee"). UnmatchedCostUSD is the part of
// the bill whose model no model row of the channel takes, so it is in CostUSD
// but in no UpstreamModel. LatestCostAt is the newest upstream cost stored for
// the channel, at any time; LatestRevenueAt is the newest charged request of
// the channel in the range after it, 0 when none followed, so a bill that only
// looks old because the channel went quiet is told from one that fell behind.
// CostGranularity is "request" for a bill read per
// request, "day" for one read per day and model and spread over the hours by
// revenue, and empty when the cost is not a bill.
//
// A disabled channel is listed when it had traffic in the range or was
// disabled automatically; StatusReason and StatusTime say why and when, or,
// for a multi-key channel still enabled, why and when its latest key was.
// KeyCount is how many keys the channel holds and DisabledKeys how many of
// them are disabled. Tasks counts the async tasks submitted to it in the range.
// Balance is the balance last read from the upstream, in dollars paid: the
// upstream's dollars times CreditPrice, the channel's credit_price setting (1
// when unset). BalanceUpdatedAt is when it was read in unix seconds; 0 means
// no balance has ever been read, whatever Balance says.
type UpstreamChannel struct {
	ID               int          `json:"id"`
	Name             string       `json:"name"`
	Status           int          `json:"status"`
	StatusReason     string       `json:"status_reason,omitempty"`
	StatusTime       int64        `json:"status_time,omitempty"`
	KeyCount         int          `json:"key_count"`
	DisabledKeys     int          `json:"disabled_keys"`
	Priority         int64        `json:"priority"`
	Host             string       `json:"host"`
	Requests         int64        `json:"requests"`
	CustomerRequests int64        `json:"customer_requests"`
	Errors           int64        `json:"errors"`
	ClientErrors     int64        `json:"client_errors"`
	FailureRate      float64      `json:"failure_rate"`
	Rescued          int64        `json:"rescued"`
	UnmatchedCostUSD float64      `json:"unmatched_cost_usd"`
	Tasks            *TaskOutcome `json:"tasks,omitempty"`
	RevenueUSD       float64      `json:"revenue_usd"`
	CostUSD          float64      `json:"cost_usd"`
	CostSource       string       `json:"cost_source"`
	CostGranularity  string       `json:"cost_granularity,omitempty"`
	// CostSince is where a counter's cost begins: the first reading of a
	// counter that had none before the range. The days before it carry
	// revenue with no cost, so the channel's margin is overstated; 0 means the
	// cost covers the whole range.
	CostSince       int64   `json:"cost_since,omitempty"`
	MonthlyFeeUSD   float64 `json:"monthly_fee_usd"`
	LatestCostAt    int64   `json:"latest_cost_at"`
	LatestRevenueAt int64   `json:"latest_revenue_at"`
	UpstreamGroup   string  `json:"upstream_group"`
	UpstreamRatio   float64 `json:"upstream_group_ratio"`
	TTFTP50         int64   `json:"ttft_p50_ms"`
	TTFTP95         int64   `json:"ttft_p95_ms"`
	LatencyP50      int64   `json:"latency_p50_s"`
	PromptTokens    int64   `json:"prompt_tokens"`
	CacheRead       int64   `json:"cache_read_tokens"`
	// CacheInput and CacheHit are the input and cache-read tokens over the
	// range's current hours only, replayed log by log, so CacheHit/CacheInput
	// is the channel's input-weighted cache rate; stale hours are left out.
	CacheInput       int64        `json:"cache_input_tokens"`
	CacheHit         int64        `json:"cache_hit_tokens"`
	CompletionTokens int64        `json:"completion_tokens"`
	Reasons          []NamedCount `json:"reasons"`
	Balance          float64      `json:"balance"`
	BalanceUpdatedAt int64        `json:"balance_updated_at"`
	CreditPrice      float64      `json:"credit_price"`
}

// UpstreamModel is one model on one channel over the range, with the
// UpstreamChannel figures of the same names. CostUSD is the upstream's bill
// for it, matched by the name the upstream billed or, under the channel's
// model mapping, by the name it was mapped from; a fee is not split by model.
type UpstreamModel struct {
	Model            string  `json:"model"`
	ChannelID        int     `json:"channel_id"`
	Requests         int64   `json:"requests"`
	CustomerRequests int64   `json:"customer_requests"`
	Errors           int64   `json:"errors"`
	ClientErrors     int64   `json:"client_errors"`
	FailureRate      float64 `json:"failure_rate"`
	Rescued          int64   `json:"rescued"`
	TTFTP50          int64   `json:"ttft_p50_ms"`
	LatencyP50       int64   `json:"latency_p50_s"`
	RevenueUSD       float64 `json:"revenue_usd"`
	CostUSD          float64 `json:"cost_usd"`
}

// UpstreamTaskCounts counts the async tasks submitted to a channel in a day
// or an hour, by how they stand now, as TaskOutcome does.
type UpstreamTaskCounts struct {
	TaskSubmitted int64 `json:"task_submitted,omitempty"`
	TaskSucceeded int64 `json:"task_succeeded,omitempty"`
	TaskFailed    int64 `json:"task_failed,omitempty"`
	TaskRunning   int64 `json:"task_running,omitempty"`
}

func (c *UpstreamTaskCounts) add(status string) {
	c.TaskSubmitted++
	switch status {
	case TaskStatusSuccess:
		c.TaskSucceeded++
	case TaskStatusFailure:
		c.TaskFailed++
	default:
		c.TaskRunning++
	}
}

// UpstreamDay is one channel's day.
type UpstreamDay struct {
	Day          int64   `json:"day"`
	ChannelID    int     `json:"channel_id"`
	Requests     int64   `json:"requests"`
	Errors       int64   `json:"errors"`
	ClientErrors int64   `json:"client_errors"`
	RevenueUSD   float64 `json:"revenue_usd"`
	CostUSD      float64 `json:"cost_usd"`
	UpstreamTaskCounts
}

// UpstreamHour is one channel's UTC hour, with the UpstreamDay figures.
// Revenue is bucketed by the hour our request began, an upstream bill by its
// own created_at, so a request near an hour's end may land in two hours. A
// task is bucketed by the hour it was submitted.
type UpstreamHour struct {
	Hour         int64   `json:"hour"`
	ChannelID    int     `json:"channel_id"`
	Requests     int64   `json:"requests"`
	Errors       int64   `json:"errors"`
	ClientErrors int64   `json:"client_errors"`
	RevenueUSD   float64 `json:"revenue_usd"`
	CostUSD      float64 `json:"cost_usd"`
	UpstreamTaskCounts
}

// UpstreamRescue counts requests that failed on From and were served by To.
type UpstreamRescue struct {
	From  int   `json:"from"`
	To    int   `json:"to"`
	Count int64 `json:"count"`
}

// UpstreamInsights is the upstream view. Hourly, like Daily, holds a row per
// hour and channel with traffic or cost, for a range up to
// insightsHourlySpan.
type UpstreamInsights struct {
	Channels []UpstreamChannel `json:"channels"`
	Models   []UpstreamModel   `json:"models"`
	Daily    []UpstreamDay     `json:"daily"`
	Hourly   []UpstreamHour    `json:"hourly,omitempty"`
	Rescues  []UpstreamRescue  `json:"rescues"`
	// CacheGroups is each billing group's input-weighted cache rate, by
	// channel, customers only, over the range's current hours.
	CacheGroups []UpstreamCacheGroup `json:"cache_groups"`
	Truncated   bool                 `json:"truncated"`
	// StaleHours counts the range's hours still stored under an older rollup
	// version, until they are rebuilt; omitted when none.
	StaleHours int `json:"stale_hours"`
}

type upstreamCostRow struct {
	ChannelId    int
	ModelName    string
	CreatedAt    int64
	Quota        int64
	QuotaPerUnit float64
}

func upstreamHost(baseURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

// GetUpstreamInsights reads the channel hours, the upstream costs and the
// async tasks over the range. A channel appears when it is enabled, was
// disabled automatically, or had traffic or tasks in the range; requests that
// never reached a channel (channel 0) are left out.
func GetUpstreamInsights(r InsightsRange) (*UpstreamInsights, error) {
	hours, stale, err := loadInsightHoursStale(r)
	if err != nil {
		return nil, err
	}
	return upstreamInsightsFromHours(r, hours, stale)
}

// upstreamInsightsFromHours computes the upstream view from hours the caller
// already loaded over r, so a view that also needs them reads the rollup once.
func upstreamInsightsFromHours(r InsightsRange, hours []*insightHour, stale int) (*UpstreamInsights, error) {
	type bucket struct {
		row          UpstreamModel
		ttft         histogram
		latency      histogram
		prompt       int64
		cacheRead    int64
		cacheInput   int64
		cacheHit     int64
		completion   int64
		reasons      map[string]int64
		rescuedFrom  map[string]int64
		quotaRevenue int64
		rootRequests int64
	}
	newBucket := func() *bucket {
		return &bucket{ttft: histogram{}, latency: histogram{}, reasons: map[string]int64{}, rescuedFrom: map[string]int64{}}
	}
	models := map[insightChannelKey]*bucket{}
	channels := map[int]*bucket{}
	type dayKey struct {
		day     int64
		channel int
	}
	days := map[dayKey]*UpstreamDay{}
	dayOf := func(day int64, channel int) *UpstreamDay {
		key := dayKey{day, channel}
		entry := days[key]
		if entry == nil {
			entry = &UpstreamDay{Day: day, ChannelID: channel}
			days[key] = entry
		}
		return entry
	}
	hourStarts := r.hourStarts()
	hourly := map[dayKey]*UpstreamHour{}
	hourOf := func(hour int64, channel int) *UpstreamHour {
		key := dayKey{hour, channel}
		entry := hourly[key]
		if entry == nil {
			entry = &UpstreamHour{Hour: hour, ChannelID: channel}
			hourly[key] = entry
		}
		return entry
	}
	result := &UpstreamInsights{StaleHours: stale, CacheGroups: upstreamCacheGroups(hours)}
	for _, hour := range hours {
		result.Truncated = result.Truncated || hour.summary.Truncated
		day := r.DayStart(hour.start)
		for key, channel := range hour.channels {
			if key.channel == 0 {
				continue
			}
			model := models[key]
			if model == nil {
				model = newBucket()
				model.row = UpstreamModel{Model: key.model, ChannelID: key.channel}
				models[key] = model
			}
			total := channels[key.channel]
			if total == nil {
				total = newBucket()
				channels[key.channel] = total
			}
			row := channel.row
			for _, b := range []*bucket{model, total} {
				b.row.Requests += row.Requests
				b.row.Errors += row.Errors
				b.row.ClientErrors += channel.clientErrors
				b.rootRequests += channel.rootRequests
				b.row.Rescued += row.Rescued
				b.quotaRevenue += row.Quota
				b.prompt += row.PromptTokens
				b.cacheRead += row.CacheRead
				if !hour.stale {
					b.cacheInput += row.InputTokens
					b.cacheHit += row.CacheRead
				}
				b.completion += row.CompletionTokens
				b.ttft.merge(channel.ttft)
				b.latency.merge(channel.latency)
				mergeCounts(b.reasons, channel.reasons)
				mergeCounts(b.rescuedFrom, channel.rescuedFrom)
			}
			entry := dayOf(day, key.channel)
			entry.Requests += row.Requests
			entry.Errors += row.Errors
			entry.ClientErrors += channel.clientErrors
			entry.RevenueUSD += float64(row.Quota) / common.QuotaPerUnit
			if hourStarts != nil {
				slot := hourOf(hour.start, key.channel)
				slot.Requests += row.Requests
				slot.Errors += row.Errors
				slot.ClientErrors += channel.clientErrors
				slot.RevenueUSD += float64(row.Quota) / common.QuotaPerUnit
			}
		}
	}

	tasks, tasksTruncated, err := readInsightTasks(r, false)
	if err != nil {
		return nil, err
	}
	result.Truncated = result.Truncated || tasksTruncated
	now := time.Now().Unix()
	taskOutcomes := map[int]*taskOutcomeBucket{}
	for _, task := range tasks {
		if task.ChannelId == 0 {
			continue
		}
		outcome := taskOutcomes[task.ChannelId]
		if outcome == nil {
			outcome = newTaskOutcomeBucket(TaskOutcome{ChannelID: task.ChannelId})
			taskOutcomes[task.ChannelId] = outcome
		}
		outcome.add(task, now)
		dayOf(r.DayStart(task.SubmitTime), task.ChannelId).add(task.Status)
		if hourStarts != nil {
			hourOf(insightHourKey(task.SubmitTime), task.ChannelId).add(task.Status)
		}
	}

	var known []*Channel
	if err := DB.Omit("key").Find(&known).Error; err != nil {
		return nil, err
	}
	var costs []upstreamCostRow
	if err := DB.Model(&UpstreamCost{}).
		Select("channel_id, model_name, created_at, quota, quota_per_unit").
		Where("created_at >= ? AND created_at < ?", r.Start, r.End).
		Scan(&costs).Error; err != nil {
		return nil, err
	}
	costByModel := map[insightChannelKey]float64{}
	costByChannel := map[int]float64{}
	unmatchedCost := map[int]float64{}
	served := make(map[insightChannelKey]int64, len(models))
	for key, model := range models {
		served[key] = model.row.Requests
	}
	costShares := upstreamCostModels(known, served)
	for _, cost := range costs {
		usd := float64(cost.Quota) / upstreamQuotaPerUnit(cost.QuotaPerUnit)
		shares := costShares(cost.ChannelId, cost.ModelName)
		if len(shares) == 0 {
			unmatchedCost[cost.ChannelId] += usd
		}
		for name, share := range shares {
			costByModel[insightChannelKey{cost.ChannelId, name}] += usd * share
		}
		costByChannel[cost.ChannelId] += usd
		dayOf(r.DayStart(cost.CreatedAt), cost.ChannelId).CostUSD += usd
		if hourStarts != nil {
			hourOf(insightHourKey(cost.CreatedAt), cost.ChannelId).CostUSD += usd
		}
	}
	type latest struct {
		ChannelId  int
		CreatedAt  int64
		GroupName  string
		GroupRatio float64
	}
	var latestRows []latest
	if err := DB.Raw(`SELECT c.channel_id, c.created_at, c.group_name, c.group_ratio FROM upstream_costs c
		JOIN (SELECT channel_id, MAX(created_at) AS created_at FROM upstream_costs GROUP BY channel_id) m
		ON c.channel_id = m.channel_id AND c.created_at = m.created_at`).Scan(&latestRows).Error; err != nil {
		return nil, err
	}
	latestOf := map[int]latest{}
	for _, row := range latestRows {
		latestOf[row.ChannelId] = row
	}
	bills, err := ReadUpstreamBillDays(r.Start-86400, r.End)
	if err != nil {
		return nil, err
	}
	billReads, err := UpstreamBillReads()
	if err != nil {
		return nil, err
	}
	if len(bills) > 0 {
		revenue, err := billHourRevenue(r, hours, bills)
		if err != nil {
			return nil, err
		}
		for _, bill := range bills {
			// A channel read per request keeps its request rows alone.
			if _, requestLevel := latestOf[bill.ChannelId]; requestLevel || bill.ModelName == "" || bill.CostUSD == 0 {
				continue
			}
			shares := costShares(bill.ChannelId, bill.ModelName)
			for hour, share := range billHourShares(r, revenue[bill.ChannelId], bill.DayStart) {
				part := bill.CostUSD * share
				if len(shares) == 0 {
					unmatchedCost[bill.ChannelId] += part
				}
				for name, modelShare := range shares {
					costByModel[insightChannelKey{bill.ChannelId, name}] += part * modelShare
				}
				costByChannel[bill.ChannelId] += part
				dayOf(r.DayStart(hour), bill.ChannelId).CostUSD += part
				if hourStarts != nil {
					hourOf(hour, bill.ChannelId).CostUSD += part
				}
			}
		}
	}
	// A channel whose upstream reports only a spend counter has no bill: its
	// cost is the rise of that counter between two readings, and it names no
	// model, so it is spread over the models the channel served by the charge
	// each carried.
	meterReads, err := ReadUpstreamMeterReads(r.Start-2*86400, r.End)
	if err != nil {
		return nil, err
	}
	meterOf := map[int]meterTotal{}
	// A counter names no model, so its cost follows the charge the channel's
	// models carried.
	meterShares := map[int]map[string]float64{}
	sharesOf := func(channel int) map[string]float64 {
		shares := map[string]float64{}
		charged := int64(0)
		for key, model := range models {
			if key.channel == channel && model.quotaRevenue > 0 {
				charged += model.quotaRevenue
			}
		}
		if charged == 0 {
			return shares
		}
		for key, model := range models {
			if key.channel == channel && model.quotaRevenue > 0 {
				shares[key.model] = float64(model.quotaRevenue) / float64(charged)
			}
		}
		return shares
	}
	// A counter names no model, so its rise is spread over the models the
	// channel served by the charge each carried. A channel whose request rows
	// cover only part of its traffic owes the difference, so the counter tops
	// those rows up rather than replacing them.
	created := make(map[int]int64, len(known))
	for _, channel := range known {
		created[channel.Id] = channel.CreatedTime
	}
	meterRises, meterStarts := meterSpend(r, meterReads, created)
	for rise, spend := range meterRises {
		if _, billed := billReads[rise.channel]; billed {
			delete(meterRises, rise)
			continue
		}
		total := meterOf[rise.channel]
		total.spent += spend
		total.read = max(total.read, rise.read)
		if start := meterStarts[rise.channel]; start > 0 && (total.since == 0 || start < total.since) {
			total.since = start
		}
		meterOf[rise.channel] = total
	}
	for channel, total := range meterOf {
		shortfall := total.spent - costByChannel[channel]
		if shortfall <= 0 {
			continue
		}
		shares, seen := meterShares[channel]
		if !seen {
			shares = sharesOf(channel)
			meterShares[channel] = shares
		}
		if len(shares) == 0 {
			unmatchedCost[channel] += shortfall
		}
		for name, share := range shares {
			costByModel[insightChannelKey{channel, name}] += shortfall * share
		}
		for rise, spend := range meterRises {
			if rise.channel != channel {
				continue
			}
			dayOf(rise.day, channel).CostUSD += shortfall * spend / total.spent
		}
		costByChannel[channel] += shortfall
	}
	fees, err := ReadUpstreamFees()
	if err != nil {
		return nil, err
	}
	span := float64(r.End-r.Start) / 86400
	for _, channel := range known {
		total := channels[channel.Id]
		outcome := taskOutcomes[channel.Id]
		if total == nil {
			listed := channel.Status == common.ChannelStatusEnabled || channel.Status == common.ChannelStatusAutoDisabled
			if !listed && outcome == nil {
				continue
			}
			total = newBucket()
		}
		reason, at := channelDisableNote(channel)
		keys, disabledKeys := channelKeyCounts(channel)
		creditPrice := channelCreditPrice(channel)
		row := UpstreamChannel{
			ID:               channel.Id,
			Name:             channel.Name,
			Status:           channel.Status,
			StatusReason:     reason,
			StatusTime:       at,
			KeyCount:         keys,
			DisabledKeys:     disabledKeys,
			Priority:         channel.GetPriority(),
			Host:             upstreamHost(channel.GetBaseURL()),
			Requests:         total.row.Requests,
			CustomerRequests: total.row.Requests - total.rootRequests,
			Errors:           total.row.Errors,
			ClientErrors:     total.row.ClientErrors,
			Rescued:          total.row.Rescued,
			FailureRate:      channelFailureRate(total.row.Requests, total.row.Errors, total.row.ClientErrors),
			UnmatchedCostUSD: unmatchedCost[channel.Id],
			RevenueUSD:       float64(max(total.quotaRevenue, 0)) / common.QuotaPerUnit,
			MonthlyFeeUSD:    fees[channel.Id],
			TTFTP50:          total.ttft.percentile(0.5),
			TTFTP95:          total.ttft.percentile(0.95),
			LatencyP50:       total.latency.percentile(0.5),
			PromptTokens:     total.prompt,
			CacheRead:        total.cacheRead,
			CacheInput:       total.cacheInput,
			CacheHit:         total.cacheHit,
			CompletionTokens: total.completion,
			Reasons:          topNamedCounts(total.reasons, 5),
			Balance:          channel.Balance * creditPrice,
			BalanceUpdatedAt: channel.BalanceUpdatedTime,
			CreditPrice:      creditPrice,
			CostSource:       UpstreamCostSourceNone,
		}
		if outcome != nil {
			tasks := outcome.result()
			row.Tasks = &tasks
		}
		metered, meteredOK := meterOf[channel.Id]
		// A counter that owed more than the request rows measured is the
		// figure to trust, and it says so on the panel.
		meterWins := meteredOK && metered.spent > 0 &&
			metered.spent >= costByChannel[channel.Id]
		if last, ok := latestOf[channel.Id]; ok && !meterWins {
			row.CostSource = UpstreamCostSourceUpstream
			row.CostUSD = costByChannel[channel.Id]
			row.LatestCostAt = last.CreatedAt
			row.UpstreamGroup = last.GroupName
			row.UpstreamRatio = last.GroupRatio
			row.CostGranularity = UpstreamCostGranularityRequest
		} else if read, billed := billReads[channel.Id]; billed {
			row.CostSource = UpstreamCostSourceUpstream
			row.CostUSD = costByChannel[channel.Id]
			row.LatestCostAt = read
			row.CostGranularity = UpstreamCostGranularityDay
		} else if meteredOK {
			row.CostSource = UpstreamCostSourceUpstream
			row.CostUSD = metered.spent
			row.LatestCostAt = metered.read
			row.CostGranularity = UpstreamCostGranularityMeter
			row.CostSince = metered.since
		} else if fee := fees[channel.Id]; fee > 0 {
			row.CostSource = UpstreamCostSourceFee
			row.CostUSD = fee * span / 30
			for _, day := range r.days() {
				dayOf(day, channel.Id).CostUSD += fee * float64(min(r.End, day+86400)-max(r.Start, day)) / 86400 / 30
			}
			for _, hour := range hourStarts {
				hourOf(hour, channel.Id).CostUSD += fee * float64(min(r.End, hour+3600)-max(r.Start, hour)) / 86400 / 30
			}
		}
		if row.CostSource == UpstreamCostSourceUpstream && row.LatestCostAt > 0 && row.RevenueUSD > 0 {
			if row.LatestRevenueAt, err = latestRevenueAfter(channel.Id, max(r.Start, row.LatestCostAt), r.End); err != nil {
				return nil, err
			}
		}
		result.Channels = append(result.Channels, row)
		for id, count := range total.rescuedFrom {
			from, err := strconv.Atoi(id)
			if err != nil {
				continue
			}
			result.Rescues = append(result.Rescues, UpstreamRescue{From: from, To: channel.Id, Count: count})
		}
	}
	slices.SortFunc(result.Channels, func(a, b UpstreamChannel) int {
		return cmp.Or(cmp.Compare(b.Requests+b.Errors, a.Requests+a.Errors), cmp.Compare(a.ID, b.ID))
	})
	for key, model := range models {
		row := model.row
		row.CustomerRequests = row.Requests - model.rootRequests
		row.FailureRate = channelFailureRate(row.Requests, row.Errors, row.ClientErrors)
		row.TTFTP50 = model.ttft.percentile(0.5)
		row.LatencyP50 = model.latency.percentile(0.5)
		row.RevenueUSD = float64(max(model.quotaRevenue, 0)) / common.QuotaPerUnit
		row.CostUSD = costByModel[key]
		result.Models = append(result.Models, row)
	}
	slices.SortFunc(result.Models, func(a, b UpstreamModel) int {
		return cmp.Or(cmp.Compare(a.Model, b.Model), cmp.Compare(b.Requests, a.Requests), cmp.Compare(a.ChannelID, b.ChannelID))
	})
	// A stored hour's revenue may be negative where a task refund outweighed
	// its charges (addQuota); a sum is stopped at zero only once it is shown.
	for _, entry := range days {
		entry.RevenueUSD = max(entry.RevenueUSD, 0)
		result.Daily = append(result.Daily, *entry)
	}
	slices.SortFunc(result.Daily, func(a, b UpstreamDay) int {
		return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.ChannelID, b.ChannelID))
	})
	for _, entry := range hourly {
		entry.RevenueUSD = max(entry.RevenueUSD, 0)
		result.Hourly = append(result.Hourly, *entry)
	}
	slices.SortFunc(result.Hourly, func(a, b UpstreamHour) int {
		return cmp.Or(cmp.Compare(a.Hour, b.Hour), cmp.Compare(a.ChannelID, b.ChannelID))
	})
	slices.SortFunc(result.Rescues, func(a, b UpstreamRescue) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})
	if result.Channels == nil {
		result.Channels = []UpstreamChannel{}
	}
	if result.Models == nil {
		result.Models = []UpstreamModel{}
	}
	if result.Daily == nil {
		result.Daily = []UpstreamDay{}
	}
	if result.Rescues == nil {
		result.Rescues = []UpstreamRescue{}
	}
	return result, nil
}

// billHourRevenue returns each channel's revenue by hour over every supplier
// day the bills begin in. The hours inside r come from hours; a day cut by
// r's edge also needs the hours outside it, which are read here.
func billHourRevenue(r InsightsRange, hours []*insightHour, bills []UpstreamBillDay) (map[int]map[int64]float64, error) {
	revenue := map[int]map[int64]float64{}
	add := func(list []*insightHour, keep func(start int64) bool) {
		for _, hour := range list {
			if !keep(hour.start) {
				continue
			}
			for key, channel := range hour.channels {
				if key.channel == 0 {
					continue
				}
				if revenue[key.channel] == nil {
					revenue[key.channel] = map[int64]float64{}
				}
				revenue[key.channel][hour.start] += float64(channel.row.Quota)
			}
		}
	}
	inRange := func(start int64) bool { return start >= r.Start && start < r.End }
	add(hours, inRange)
	edges := map[int64]bool{}
	for _, bill := range bills {
		if bill.DayStart+86400 <= r.Start || bill.DayStart >= r.End {
			continue
		}
		if bill.DayStart < r.Start || bill.DayStart+86400 > r.End {
			edges[bill.DayStart] = true
		}
	}
	for day := range edges {
		outside, _, err := loadInsightHoursStale(InsightsRange{Start: day, End: day + 86400})
		if err != nil {
			return nil, err
		}
		add(outside, func(start int64) bool { return !inRange(start) })
	}
	return revenue, nil
}

// billHourShares returns the share of a supplier day's bill that each hour
// of the day inside r takes: the channel's revenue in the hour over its
// revenue over the whole day. A day the channel earned nothing in is split
// evenly over its 24 hours. Shares over the whole day sum to one, so a day
// cut by r's edge takes only its hours inside r.
func billHourShares(r InsightsRange, revenue map[int64]float64, dayStart int64) map[int64]float64 {
	var dayRevenue float64
	for i := range 24 {
		dayRevenue += revenue[dayStart+int64(i)*3600]
	}
	shares := map[int64]float64{}
	for i := range 24 {
		hour := dayStart + int64(i)*3600
		if hour < r.Start || hour >= r.End {
			continue
		}
		if dayRevenue == 0 {
			shares[hour] = 1.0 / 24
		} else {
			shares[hour] = revenue[hour] / dayRevenue
		}
	}
	return shares
}

// channelFailureRate is the attempts that failed through the channel's fault
// over every attempt on it.
func channelFailureRate(requests, errors, clientErrors int64) float64 {
	return ratio(float64(errors-clientErrors), float64(requests+errors))
}

// channelDisableNote is why and when the channel was disabled, or, for a
// multi-key channel, why and when its most recent key was.
func channelDisableNote(channel *Channel) (string, int64) {
	if channel.Status != common.ChannelStatusEnabled && channel.OtherInfo != "" {
		var info struct {
			StatusReason string `json:"status_reason"`
			StatusTime   int64  `json:"status_time"`
		}
		if common.UnmarshalJsonStr(channel.OtherInfo, &info) == nil && (info.StatusReason != "" || info.StatusTime > 0) {
			return info.StatusReason, info.StatusTime
		}
	}
	var reason string
	var at int64
	for index, disabled := range channel.ChannelInfo.MultiKeyDisabledTime {
		if status, ok := channel.ChannelInfo.MultiKeyStatusList[index]; ok && status != common.ChannelStatusEnabled && disabled > at {
			reason, at = channel.ChannelInfo.MultiKeyDisabledReason[index], disabled
		}
	}
	return reason, at
}

// channelKeyCounts is how many keys the channel holds and how many of them
// are disabled.
func channelKeyCounts(channel *Channel) (int, int) {
	if !channel.ChannelInfo.IsMultiKey {
		return 1, 0
	}
	disabled := 0
	for _, status := range channel.ChannelInfo.MultiKeyStatusList {
		if status != common.ChannelStatusEnabled {
			disabled++
		}
	}
	return channel.ChannelInfo.MultiKeySize, disabled
}

// upstreamCostModels returns how an upstream bill for a model on a channel
// splits over the channel's model rows, keyed by the name our logs carry: all
// to the row of the billed name when there is one, else over the rows of the
// names the channel's model mapping sent upstream as it, by served requests.
// It is empty when no row takes the bill.
func upstreamCostModels(channels []*Channel, served map[insightChannelKey]int64) func(channel int, billed string) map[string]float64 {
	mappedFrom := map[insightChannelKey][]string{}
	for _, channel := range channels {
		var mapping map[string]string
		if common.UnmarshalJsonStr(channel.GetModelMapping(), &mapping) != nil {
			continue
		}
		for from, to := range mapping {
			if from != to {
				key := insightChannelKey{channel.Id, to}
				mappedFrom[key] = append(mappedFrom[key], from)
			}
		}
	}
	resolved := map[insightChannelKey]map[string]float64{}
	return func(channel int, billed string) map[string]float64 {
		key := insightChannelKey{channel, billed}
		if shares, ok := resolved[key]; ok {
			return shares
		}
		shares := map[string]float64{}
		if _, ok := served[key]; ok {
			shares[billed] = 1
		} else {
			var names []string
			var total int64
			for _, name := range mappedFrom[key] {
				if requests, ok := served[insightChannelKey{channel, name}]; ok {
					names = append(names, name)
					total += requests
				}
			}
			for _, name := range names {
				if total > 0 {
					shares[name] = float64(served[insightChannelKey{channel, name}]) / float64(total)
				} else {
					shares[name] = 1 / float64(len(names))
				}
			}
		}
		resolved[key] = shares
		return shares
	}
}

// upstreamQuotaPerUnit is new-api's default when the upstream did not say.
func upstreamQuotaPerUnit(perUnit float64) float64 {
	if perUnit <= 0 {
		return 500000
	}
	return perUnit
}

// topNamedCounts lists the n largest counts, largest first.
func topNamedCounts(counts map[string]int64, n int) []NamedCount {
	list := make([]NamedCount, 0, len(counts))
	for name, count := range counts {
		list = append(list, NamedCount{Name: name, Count: count})
	}
	slices.SortFunc(list, func(a, b NamedCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name))
	})
	if len(list) > n {
		list = list[:n]
	}
	return list
}

// latestRevenueAfter is the newest charged request of a channel in (from, to),
// or 0. from is the channel's newest bill, so the read stays short.
func latestRevenueAfter(channelId int, from, to int64) (int64, error) {
	var latest []int64
	err := LOG_DB.Model(&Log{}).Where("type = ? AND channel_id = ? AND quota > 0 AND created_at > ? AND created_at < ?",
		LogTypeConsume, channelId, from, to).Order("created_at DESC").Limit(1).Pluck("created_at", &latest).Error
	if err != nil || len(latest) == 0 {
		return 0, err
	}
	return latest[0], nil
}

// UpstreamCostStaleSeconds: a bill behind the channel's newest charged
// request by more than this leaves revenue without its cost.
const UpstreamCostStaleSeconds = 1800

// UpstreamCostBehind says the channel's newest bill is older than its newest
// charged request by more than UpstreamCostStaleSeconds.
func UpstreamCostBehind(channel UpstreamChannel) bool {
	return channel.CostSource == UpstreamCostSourceUpstream && channel.LatestCostAt > 0 &&
		channel.LatestRevenueAt-channel.LatestCostAt > UpstreamCostStaleSeconds
}
