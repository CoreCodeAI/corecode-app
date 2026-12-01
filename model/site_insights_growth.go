package model

import (
	"cmp"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// FunnelRow is one segment of the sign-up funnel. Activated users sent at
// least one request; paid users completed a gateway order; repeat users
// completed two or more.
type FunnelRow struct {
	Segment    string `json:"segment"`
	Registered int64  `json:"registered"`
	Activated  int64  `json:"activated"`
	Paid       int64  `json:"paid"`
	Repeat     int64  `json:"repeat"`
}

// GrowthDay is one day of sign-ups and of what those sign-ups went on to do.
type GrowthDay struct {
	Day        int64 `json:"day"`
	Registered int64 `json:"registered"`
	Activated  int64 `json:"activated"`
	Paid       int64 `json:"paid"`
}

// GrowthHour is one sign-up hour of the GrowthDay figures.
type GrowthHour struct {
	Hour       int64 `json:"hour"`
	Registered int64 `json:"registered"`
	Activated  int64 `json:"activated"`
	Paid       int64 `json:"paid"`
}

// GrowthInsights follows the accounts created in the range through the
// funnel, up to now. Hourly is every UTC hour of a range up to
// insightsHourlySpan.
type GrowthInsights struct {
	Funnel   FunnelRow    `json:"funnel"`
	BySource []FunnelRow  `json:"by_source"`
	ByInvite []FunnelRow  `json:"by_invite"`
	Daily    []GrowthDay  `json:"daily"`
	Hourly   []GrowthHour `json:"hourly,omitempty"`
	// SubscriptionToTopup counts plan buyers among the cohort who later
	// topped up the wallet too: how many trial buyers converted.
	SubscriptionBuyers  int64 `json:"subscription_buyers"`
	SubscriptionToTopup int64 `json:"subscription_to_topup"`
	// FirstPayment is how long the cohort's payers took to pay for the first
	// time, counted from sign-up. A payment made after the range's end is not
	// counted, so the timing is over the same window as PayerActivity.
	FirstPayment PaymentTiming `json:"first_payment"`
	// PayerActivity follows every account that paid before the range's end
	// through the last two weeks of the range.
	PayerActivity PayerActivity `json:"payer_activity"`
	// Topups is the money paid on each day of the range, by the day the order
	// was paid, whoever signed up on it. Additive: an older console ignores it.
	Topups []GrowthTopupDay `json:"topups"`
	// Acquisition groups the cohort by channel: the utm source the cc_ft
	// cookie carried at sign-up, else the invite code of the promotion channel
	// that invited the account, else the cookie's referrer. AcquisitionChannel
	// gives the order.
	Acquisition []AcquisitionRow `json:"acquisition"`
}

// AcquisitionRow is one first-touch channel of the cohort: how many accounts
// arrived through it, and what they went on to pay and consume. Paid and the
// amounts follow the whole cohort up to now, like Funnel.
type AcquisitionRow struct {
	Channel        string  `json:"channel"`
	Registered     int64   `json:"registered"`
	Paid           int64   `json:"paid"`
	PaidAmount     float64 `json:"paid_amount"`
	ConsumptionUSD float64 `json:"consumption_usd"`
}

// PaymentTiming is the time from sign-up to first payment over the cohort's
// payers. MedianHours is the median of those times, in hours. The four counts
// split the payers by whole days since sign-up (0 is the same day, then 1 to 3,
// 4 to 7, and later), and sum to Payers. WithinDay is the share of payers in
// SameDay; WithinWeek the share in SameDay, Days1To3 and Days4To7.
type PaymentTiming struct {
	Payers      int64   `json:"payers"`
	MedianHours float64 `json:"median_hours"`
	WithinDay   float64 `json:"within_day"`
	WithinWeek  float64 `json:"within_week"`
	SameDay     int64   `json:"same_day"`
	Days1To3    int64   `json:"days_1_3"`
	Days4To7    int64   `json:"days_4_7"`
	Later       int64   `json:"later"`
}

// PayerActivity counts the accounts that paid before the range's end. Active
// used quota in the last 14 days of the range; Lapsed used quota in the 14
// days before those and none in the last 14. Top lists the largest earlier
// spenders among the lapsed payers.
type PayerActivity struct {
	Payers int64         `json:"payers"`
	Active int64         `json:"active"`
	Lapsed int64         `json:"lapsed"`
	Top    []LapsedPayer `json:"top"`
}

// LapsedPayer is a lapsed payer with the quota used in the window before the
// last 14 days.
type LapsedPayer struct {
	UserRef
	QuotaUSD float64 `json:"quota_usd"`
}

// lapsedPayerDays is the length of each of the two windows PayerActivity
// compares; lapsedPayersListed is how many lapsed payers it names.
const (
	lapsedPayerDays    = 14
	lapsedPayersListed = 5
)

func GetGrowthInsights(r InsightsRange) (*GrowthInsights, error) {
	users, err := readRiskUsers(func(tx *gorm.DB) *gorm.DB {
		return tx.Where("created_at >= ? AND created_at < ? AND role < ?", r.Start, r.End, customerRoleBound)
	})
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(users))
	inviterIDs := make([]int, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.Id)
		if user.InviterId > 0 {
			inviterIDs = append(inviterIDs, user.InviterId)
		}
	}
	slices.Sort(inviterIDs)
	inviterIDs = slices.Compact(inviterIDs)
	orders, err := readPaidOrders(0, 0)
	if err != nil {
		return nil, err
	}
	acquisitions, err := readUserAcquisitionsByID(ids)
	if err != nil {
		return nil, err
	}
	channelCodes, err := readPromotionChannelCodes(inviterIDs)
	if err != nil {
		return nil, err
	}
	firstPaid := firstPaidTimes(orders)
	cohort := make(map[int]bool, len(ids))
	for _, id := range ids {
		cohort[id] = true
	}
	paidOrders := make(map[int]int)
	paidMoney := make(map[int]float64)
	boughtPlan := make(map[int]bool)
	toppedUp := make(map[int]bool)
	for _, order := range orders {
		if !cohort[order.UserId] || order.Money <= 0 {
			continue
		}
		paidOrders[order.UserId]++
		paidMoney[order.UserId] += order.Money
		if order.Subscription {
			boughtPlan[order.UserId] = true
		} else {
			toppedUp[order.UserId] = true
		}
	}
	payDelays := make([]int64, 0, len(ids))

	result := &GrowthInsights{Funnel: FunnelRow{Segment: "all"}}
	sources := make(map[string]*FunnelRow)
	invites := map[string]*FunnelRow{"invited": {Segment: "invited"}, "organic": {Segment: "organic"}}
	channels := make(map[string]*AcquisitionRow)
	days := make(map[int64]*GrowthDay)
	for _, day := range r.days() {
		days[day] = &GrowthDay{Day: day}
	}
	hourStarts := r.hourStarts()
	hourly := make(map[int64]*GrowthHour, len(hourStarts))
	for _, start := range hourStarts {
		hourly[start] = &GrowthHour{Hour: start}
	}
	add := func(row *FunnelRow, activated, paid, repeat bool) {
		row.Registered++
		if activated {
			row.Activated++
		}
		if paid {
			row.Paid++
		}
		if repeat {
			row.Repeat++
		}
	}
	for _, user := range users {
		activated := user.RequestCount > 0
		paid := paidOrders[user.Id] > 0
		repeat := paidOrders[user.Id] > 1
		add(&result.Funnel, activated, paid, repeat)
		method := signupMethod(user)
		if sources[method] == nil {
			sources[method] = &FunnelRow{Segment: method}
		}
		add(sources[method], activated, paid, repeat)
		invite := "organic"
		if user.InviterId > 0 {
			invite = "invited"
		}
		add(invites[invite], activated, paid, repeat)
		var touch *UserAcquisition
		if row, ok := acquisitions[user.Id]; ok {
			touch = &row
		}
		channel := AcquisitionChannel(touch, channelCodes[user.InviterId], user.InviterId > 0)
		if channels[channel] == nil {
			channels[channel] = &AcquisitionRow{Channel: channel}
		}
		acquisition := channels[channel]
		acquisition.Registered++
		if paid {
			acquisition.Paid++
		}
		acquisition.PaidAmount += paidMoney[user.Id]
		acquisition.ConsumptionUSD += float64(user.UsedQuota)
		if day := days[r.DayStart(user.CreatedAt)]; day != nil {
			day.Registered++
			if activated {
				day.Activated++
			}
			if paid {
				day.Paid++
			}
		}
		if hour := hourly[insightHourKey(user.CreatedAt)]; hour != nil {
			hour.Registered++
			if activated {
				hour.Activated++
			}
			if paid {
				hour.Paid++
			}
		}
		if boughtPlan[user.Id] {
			result.SubscriptionBuyers++
			if toppedUp[user.Id] {
				result.SubscriptionToTopup++
			}
		}
		// A payment after the range's end is not part of the range's timing.
		if first, ok := firstPaid[user.Id]; ok && first < r.End {
			payDelays = append(payDelays, max(first-user.CreatedAt, 0))
		}
	}
	result.FirstPayment = firstPaymentTiming(payDelays)
	activity, err := readPayerActivity(r, firstPaid)
	if err != nil {
		return nil, err
	}
	result.PayerActivity = activity
	staff, err := StaffUserIDs()
	if err != nil {
		return nil, err
	}
	result.Topups = growthTopups(r, orders, staff)
	for _, row := range sources {
		result.BySource = append(result.BySource, *row)
	}
	slices.SortFunc(result.BySource, func(a, b FunnelRow) int {
		return cmp.Or(cmp.Compare(b.Registered, a.Registered), cmp.Compare(a.Segment, b.Segment))
	})
	result.ByInvite = []FunnelRow{*invites["organic"], *invites["invited"]}
	for _, row := range channels {
		row.PaidAmount = roundTo(row.PaidAmount, 2)
		row.ConsumptionUSD = roundTo(max(row.ConsumptionUSD, 0)/common.QuotaPerUnit, 4)
		result.Acquisition = append(result.Acquisition, *row)
	}
	slices.SortFunc(result.Acquisition, func(a, b AcquisitionRow) int {
		return cmp.Or(cmp.Compare(b.Registered, a.Registered), cmp.Compare(a.Channel, b.Channel))
	})
	for _, day := range days {
		result.Daily = append(result.Daily, *day)
	}
	slices.SortFunc(result.Daily, func(a, b GrowthDay) int { return cmp.Compare(a.Day, b.Day) })
	for _, start := range hourStarts {
		result.Hourly = append(result.Hourly, *hourly[start])
	}
	return result, nil
}

// firstPaidTimes maps each account that paid money to the time of its first
// paid order. A top-up and a plan bought with money both count; an order for
// no money does not. Growth and channels share it.
func firstPaidTimes(orders []paidOrder) map[int]int64 {
	first := make(map[int]int64)
	for _, order := range orders {
		if order.Money <= 0 {
			continue
		}
		if at, ok := first[order.UserId]; !ok || order.CreateTime < at {
			first[order.UserId] = order.CreateTime
		}
	}
	return first
}

// firstPaymentTiming summarises the seconds from sign-up to first payment, one
// per payer.
func firstPaymentTiming(delays []int64) PaymentTiming {
	timing := PaymentTiming{Payers: int64(len(delays))}
	if len(delays) == 0 {
		return timing
	}
	slices.Sort(delays)
	mid := len(delays) / 2
	median := float64(delays[mid])
	if len(delays)%2 == 0 {
		median = float64(delays[mid-1]+delays[mid]) / 2
	}
	timing.MedianHours = roundTo(median/3600, 1)
	for _, delay := range delays {
		switch days := delay / 86400; {
		case days == 0:
			timing.SameDay++
		case days <= 3:
			timing.Days1To3++
		case days <= 7:
			timing.Days4To7++
		default:
			timing.Later++
		}
	}
	timing.WithinDay = ratio(float64(timing.SameDay), float64(timing.Payers))
	timing.WithinWeek = ratio(float64(timing.SameDay+timing.Days1To3+timing.Days4To7), float64(timing.Payers))
	return timing
}

// readPayerActivity classifies the customers in firstPaid who paid before the
// range's end by the quota they used in the last lapsedPayerDays of the range
// and in the lapsedPayerDays before those. It reads the user-hour rollup for
// those 28 days, not the logs, and looks roles up among the payers only.
func readPayerActivity(r InsightsRange, firstPaid map[int]int64) (PayerActivity, error) {
	result := PayerActivity{Top: []LapsedPayer{}}
	var payers []int
	for id, first := range firstPaid {
		if first < r.End {
			payers = append(payers, id)
		}
	}
	staff := make(map[int]bool)
	for chunk := range slices.Chunk(payers, sharedAddressChunk) {
		var ids []int
		if err := DB.Model(&User{}).Unscoped().Where("id IN ? AND role >= ?", chunk, customerRoleBound).Pluck("id", &ids).Error; err != nil {
			return result, err
		}
		for _, id := range ids {
			staff[id] = true
		}
	}
	lastFrom := insightHourKey(r.End - lapsedPayerDays*86400)
	hours, err := loadInsightHours(InsightsRange{Start: insightHourKey(r.End - 2*lapsedPayerDays*86400), End: r.End})
	if err != nil {
		return result, err
	}
	earlier := make(map[int]int64)
	active := make(map[int]bool)
	for _, hour := range hours {
		for userID, user := range hour.users {
			if user.Quota <= 0 {
				continue
			}
			if hour.start >= lastFrom {
				active[userID] = true
			} else {
				earlier[userID] += user.Quota
			}
		}
	}
	lapsed := []LapsedPayer{}
	for _, id := range payers {
		if staff[id] {
			continue
		}
		result.Payers++
		switch {
		case active[id]:
			result.Active++
		case earlier[id] > 0:
			result.Lapsed++
			lapsed = append(lapsed, LapsedPayer{UserRef: UserRef{UserID: id}, QuotaUSD: quotaUSD(earlier[id])})
		}
	}
	slices.SortFunc(lapsed, func(a, b LapsedPayer) int {
		return cmp.Or(cmp.Compare(b.QuotaUSD, a.QuotaUSD), cmp.Compare(a.UserID, b.UserID))
	})
	lapsed = lapsed[:min(len(lapsed), lapsedPayersListed)]
	ids := make([]int, 0, len(lapsed))
	for _, payer := range lapsed {
		ids = append(ids, payer.UserID)
	}
	names, err := usernamesByID(ids)
	if err != nil {
		return result, err
	}
	for i := range lapsed {
		lapsed[i].Username = names[lapsed[i].UserID]
	}
	result.Top = lapsed
	return result, nil
}

// ActivityDay is one day of active users and consumption. ClaudeQuotaUSD is
// the part of QuotaUSD charged for Claude models (VendorClaude).
type ActivityDay struct {
	Day            int64   `json:"day"`
	DAU            int64   `json:"dau"`
	WAU            int64   `json:"wau"`
	Requests       int64   `json:"requests"`
	QuotaUSD       float64 `json:"quota_usd"`
	ClaudeQuotaUSD float64 `json:"claude_quota_usd"`
}

// ActivityHour is one hour of customers' activity: who sent requests, how
// many, and their list-price cost in USD, as on ActivityDay.
type ActivityHour struct {
	Hour        int64   `json:"hour"`
	ActiveUsers int64   `json:"active_users"`
	Requests    int64   `json:"requests"`
	QuotaUSD    float64 `json:"quota_usd"`
}

// RetentionCohort is the share of one day's sign-ups active on each of the
// following days; Days[0] is the sign-up day. Days past now are left out.
// Active counts the sign-ups active on each of those days, the numerators of
// Days. Activated and Paid are the same cohort narrowed to the sign-ups who
// made a request and to those who paid, each with its own counts.
type RetentionCohort struct {
	Day       int64            `json:"day"`
	Size      int64            `json:"size"`
	Days      []float64        `json:"days"`
	Active    []int64          `json:"active"`
	Activated RetentionSegment `json:"activated"`
	Paid      RetentionSegment `json:"paid"`
}

// RetentionSegment is a part of a RetentionCohort: its sign-ups and how many
// of them were active on each of the cohort's days, as Active.
type RetentionSegment struct {
	Size   int64   `json:"size"`
	Active []int64 `json:"active"`
}

// UserSpend is one user's consumption in the range.
type UserSpend struct {
	UserRef
	QuotaUSD float64 `json:"quota_usd"`
	Requests int64   `json:"requests"`
	Share    float64 `json:"share"`
}

// ActivityInsights reads the hourly quota_data aggregates, customers only:
// staff's rows are left out of every figure, as on the capacity and funds
// views, and their consumption is RootQuotaUSD, a name kept from when only root
// was staff. A user is active in a span when a request of theirs came back
// with usage (tokens or a charge); Requests counts every logged request, those
// without usage included.
// ClaudeQuotaUSD is the part of QuotaUSD charged for Claude models. Hourly is
// every UTC hour of a range up to insightsHourlySpan.
type ActivityInsights struct {
	ActiveUsers    int64             `json:"active_users"`
	QuotaUSD       float64           `json:"quota_usd"`
	ClaudeQuotaUSD float64           `json:"claude_quota_usd"`
	RootQuotaUSD   float64           `json:"root_quota_usd"`
	Requests       int64             `json:"requests"`
	Daily          []ActivityDay     `json:"daily"`
	Hourly         []ActivityHour    `json:"hourly,omitempty"`
	Retention      []RetentionCohort `json:"retention"`
	TopUsers       []UserSpend       `json:"top_users"`
	Top1Share      float64           `json:"top1_share"`
	Top3Share      float64           `json:"top3_share"`
	Top10Share     float64           `json:"top10_share"`
	// RetentionWeeks is the same sign-ups grouped by week, each with how many
	// were active in each later week; SpendTiers splits the range's customers
	// by what they spent, for every vendor and for each of Claude, GPT and the
	// rest; SilentPayers spreads the accounts that paid before the range's end
	// by how long ago they last spent quota. All are additive.
	RetentionWeeks []RetentionWeek  `json:"retention_weeks"`
	SpendTiers     []SpendTierGroup `json:"spend_tiers"`
	SilentPayers   SilentPayers     `json:"silent_payers"`
}

// retentionDays is how many days after sign-up retention reports. The cohorts
// are read from the range's own activity, so a 30-day range has every day it
// reports without a further read.
const retentionDays = 30

func GetActivityInsights(r InsightsRange) (*ActivityInsights, error) {
	// WAU on the first day needs the six days before it.
	rows, err := readInsightQuota(r.DayStart(r.Start)-6*86400, r.End)
	if err != nil {
		return nil, err
	}
	activeByDay := make(map[int64]map[int]bool)
	result := &ActivityInsights{}
	days := make(map[int64]*ActivityDay)
	for _, day := range r.days() {
		days[day] = &ActivityDay{Day: day}
	}
	hourStarts := r.hourStarts()
	hourly := make(map[int64]*ActivityHour, len(hourStarts))
	activeByHour := make(map[int64]map[int]bool, len(hourStarts))
	for _, start := range hourStarts {
		hourly[start] = &ActivityHour{Hour: start}
		activeByHour[start] = make(map[int]bool)
	}
	staff, err := StaffUserIDs()
	if err != nil {
		return nil, err
	}
	spend := make(map[int]*UserSpend)
	vendorSpend := newVendorSpend()
	active := make(map[int]bool)
	var total, claude, rootQuota int64
	// quota_data rows are keyed at their hour's start, so the hour a range
	// starts in is counted whole: the first row that counts is the one at
	// that hour's start, not at the range's start.
	firstHour := insightHourKey(r.Start)
	for _, row := range rows {
		if slices.Contains(staff, row.UserID) {
			if row.CreatedAt >= firstHour {
				rootQuota += int64(row.Quota)
			}
			continue
		}
		used := row.Quota > 0 || row.TokenUsed > 0
		day := r.DayStart(row.CreatedAt)
		if used {
			if activeByDay[day] == nil {
				activeByDay[day] = make(map[int]bool)
			}
			activeByDay[day][row.UserID] = true
		}
		if row.CreatedAt < firstHour {
			continue
		}
		if used {
			active[row.UserID] = true
		}
		isClaude := ModelVendor(row.ModelName) == VendorClaude
		total += int64(row.Quota)
		if isClaude {
			claude += int64(row.Quota)
		}
		result.Requests += int64(row.Count)
		if bucket := days[day]; bucket != nil {
			bucket.Requests += int64(row.Count)
			bucket.QuotaUSD += float64(row.Quota)
			if isClaude {
				bucket.ClaudeQuotaUSD += float64(row.Quota)
			}
		}
		if hour := hourly[insightHourKey(row.CreatedAt)]; hour != nil {
			if used {
				activeByHour[hour.Hour][row.UserID] = true
			}
			hour.Requests += int64(row.Count)
			hour.QuotaUSD += float64(row.Quota)
		}
		user := spend[row.UserID]
		if user == nil {
			user = &UserSpend{UserRef: UserRef{UserID: row.UserID, Username: row.Username}}
			spend[row.UserID] = user
		}
		user.QuotaUSD += float64(row.Quota)
		user.Requests += int64(row.Count)
		vendorSpend.add(row.UserID, row.ModelName, int64(row.Quota))
	}
	result.SpendTiers = vendorSpend.tiers()
	result.ActiveUsers = int64(len(active))
	result.QuotaUSD = quotaUSD(total)
	result.ClaudeQuotaUSD = quotaUSD(claude)
	result.RootQuotaUSD = quotaUSD(rootQuota)
	for day, bucket := range days {
		bucket.DAU = int64(len(activeByDay[day]))
		week := make(map[int]bool)
		for back := int64(0); back < 7; back++ {
			for id := range activeByDay[day-back*86400] {
				week[id] = true
			}
		}
		bucket.WAU = int64(len(week))
		bucket.QuotaUSD = quotaUSD(int64(bucket.QuotaUSD))
		bucket.ClaudeQuotaUSD = quotaUSD(int64(bucket.ClaudeQuotaUSD))
		result.Daily = append(result.Daily, *bucket)
	}
	slices.SortFunc(result.Daily, func(a, b ActivityDay) int { return cmp.Compare(a.Day, b.Day) })
	for _, start := range hourStarts {
		hour := hourly[start]
		hour.ActiveUsers = int64(len(activeByHour[start]))
		hour.QuotaUSD = quotaUSD(int64(hour.QuotaUSD))
		result.Hourly = append(result.Hourly, *hour)
	}

	users := make([]UserSpend, 0, len(spend))
	for _, user := range spend {
		user.Share = ratio(user.QuotaUSD, float64(total))
		user.QuotaUSD = quotaUSD(int64(user.QuotaUSD))
		users = append(users, *user)
	}
	slices.SortFunc(users, func(a, b UserSpend) int { return cmp.Compare(b.QuotaUSD, a.QuotaUSD) })
	topShare := func(n int) float64 {
		var share float64
		for _, user := range users[:min(n, len(users))] {
			share += user.Share
		}
		return roundTo(share, 4)
	}
	result.Top1Share, result.Top3Share, result.Top10Share = topShare(1), topShare(3), topShare(10)
	result.TopUsers = users[:min(len(users), insightsTopN*2)]

	signups, err := readRetentionSignups(r)
	if err != nil {
		return nil, err
	}
	result.Retention = retentionCohorts(r, activeByDay, signups)
	result.RetentionWeeks = retentionWeeks(r, activeByDay, signups)
	if result.SilentPayers, err = readSilentPayers(r, signups.firstPaid, time.Now().Unix()); err != nil {
		return nil, err
	}
	return result, nil
}

// retentionCohorts groups the range's sign-ups by day, newest 30 days at
// most, and reads their activity from activeByDay. A cohort's activated part
// is the sign-ups the funnel counts as activated (a request, RequestCount) and
// its paid part those with a paid order, as the funnel counts payers.
func retentionCohorts(r InsightsRange, activeByDay map[int64]map[int]bool, signups retentionSignups) []RetentionCohort {
	start := max(r.Start, r.DayStart(r.End)-29*86400)
	members := make(map[int64][]riskUserRow)
	for _, user := range signups.users {
		if user.CreatedAt < start {
			continue
		}
		day := r.DayStart(user.CreatedAt)
		members[day] = append(members[day], user)
	}
	today := r.DayStart(r.End - 1)
	result := make([]RetentionCohort, 0, len(members))
	for day, rows := range members {
		var ids, activated, paid []int
		for _, user := range rows {
			ids = append(ids, user.Id)
			if user.RequestCount > 0 {
				activated = append(activated, user.Id)
			}
			if hasPaid(signups, user.Id) {
				paid = append(paid, user.Id)
			}
		}
		cohort := RetentionCohort{Day: day, Size: int64(len(ids)),
			Activated: RetentionSegment{Size: int64(len(activated))}, Paid: RetentionSegment{Size: int64(len(paid))}}
		for offset := int64(0); offset < retentionDays && day+offset*86400 <= today; offset++ {
			activeIDs := activeByDay[day+offset*86400]
			count := countActive(activeIDs, ids)
			cohort.Active = append(cohort.Active, count)
			cohort.Days = append(cohort.Days, ratio(float64(count), float64(len(ids))))
			cohort.Activated.Active = append(cohort.Activated.Active, countActive(activeIDs, activated))
			cohort.Paid.Active = append(cohort.Paid.Active, countActive(activeIDs, paid))
		}
		result = append(result, cohort)
	}
	slices.SortFunc(result, func(a, b RetentionCohort) int { return cmp.Compare(b.Day, a.Day) })
	return result
}

// countActive counts the ids that are active in a day.
func countActive(active map[int]bool, ids []int) int64 {
	var count int64
	for _, id := range ids {
		if active[id] {
			count++
		}
	}
	return count
}
