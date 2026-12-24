package controller

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

// The root dashboard's views. Each reads start_time and end_time (unix
// seconds, end exclusive) and tz_offset (minutes east of UTC), and rejects a
// span longer than its own bound. The range starts on the hour it is sent in
// (model.ResolveInsightsRange); its end is used as sent.

func insightsRange(c *gin.Context, maxDays int64) (model.InsightsRange, bool) {
	start, _ := strconv.ParseInt(c.Query("start_time"), 10, 64)
	end, _ := strconv.ParseInt(c.Query("end_time"), 10, 64)
	offset, err := strconv.ParseInt(c.DefaultQuery("tz_offset", "0"), 10, 64)
	if err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return model.InsightsRange{}, false
	}
	r, ok := model.ResolveInsightsRange(start, end, offset*60, maxDays)
	if !ok {
		common.ApiErrorT(c, "Invalid parameters")
	}
	return r, ok
}

// serveInsights answers with the view's result and logs_since, the earliest
// request log the rollups read: an hour before it has no data. logs_since is
// added beside the view's own fields, so no view's struct carries it.
func serveInsights[T any](c *gin.Context, maxDays int64, read func(model.InsightsRange) (T, error)) {
	r, ok := insightsRange(c, maxDays)
	if !ok {
		return
	}
	result, err := read(r)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	logsSince, err := model.InsightLogsSince()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	body, err := common.Marshal(result)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var fields map[string]json.RawMessage
	if err := common.Unmarshal(body, &fields); err != nil {
		common.ApiError(c, err)
		return
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	if fields["logs_since"], err = common.Marshal(logsSince); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, fields)
}

// GetSub2APIQuota serves the collector's shared, credential-free snapshot.
func GetSub2APIQuota(c *gin.Context) {
	view, err := service.ReadSub2APIQuota(c.Request.Context())
	if err != nil {
		common.ApiError(c, errors.New("Account quota snapshot unavailable"))
		return
	}
	common.ApiSuccess(c, view)
}

// GetSub2APILimits serves the usage and concurrency limits of the account pool.
func GetSub2APILimits(c *gin.Context) {
	view, err := service.ReadSub2APILimits(c.Request.Context())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// SetSub2APIPlatformLimits replaces a platform's limits; a null window goes back
// to the platform's single percentage, a null concurrency leaves the accounts'
// numbers alone.
func SetSub2APIPlatformLimits(c *gin.Context) {
	setSub2APILimits(c, func(limits service.Sub2APILimits) (*service.Sub2APILimitsView, error) {
		return service.SetSub2APIPlatformLimits(c.Request.Context(), c.Param("platform"), limits)
	})
}

// SetSub2APIAccountLimits replaces one account's own limits; null follows the
// platform.
func SetSub2APIAccountLimits(c *gin.Context) {
	accountID, err := strconv.ParseInt(c.Param("account_id"), 10, 64)
	if err != nil || accountID <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	setSub2APILimits(c, func(limits service.Sub2APILimits) (*service.Sub2APILimitsView, error) {
		return service.SetSub2APIAccountLimits(c.Request.Context(), accountID, limits)
	})
}

func setSub2APILimits(c *gin.Context, save func(service.Sub2APILimits) (*service.Sub2APILimitsView, error)) {
	var request struct {
		Limits      *service.Sub2APIWindowLimits `json:"limits"`
		Concurrency *int                         `json:"concurrency"`
	}
	if common.DecodeJson(c.Request.Body, &request) != nil || request.Limits == nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	limits := service.Sub2APILimits{Limits: *request.Limits, Concurrency: request.Concurrency}
	if !limits.Valid() {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	view, err := save(limits)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

// LiveUserConcurrency is one user's requests in flight on this instance.
// LimitSource is "user" for a per-user override, "tier" for a paid-total
// tier and "group" otherwise.
type LiveUserConcurrency struct {
	model.UserRef
	InFlight    int    `json:"in_flight"`
	Limit       int    `json:"limit"`
	LimitSource string `json:"limit_source"`
}

// UserConcurrencyOverride is one per-user limit, with the group limit it
// replaces.
type UserConcurrencyOverride struct {
	model.UserRef
	Group      string `json:"group"`
	Limit      int    `json:"limit"`
	GroupLimit int    `json:"group_limit"`
	InFlight   int    `json:"in_flight"`
}

// CapacityResponse adds the requests in flight on this process, the per-user
// limit's rejections and the engine pool to the logs view. Staff are left out
// of all of them.
type CapacityResponse struct {
	*model.CapacityInsights
	InFlight            int                                 `json:"in_flight"`
	InFlightUsers       []LiveUserConcurrency               `json:"in_flight_users"`
	LimitRejections     []model.CountPoint                  `json:"limit_rejections"`
	LimitRejectionTotal int64                               `json:"limit_rejection_total"`
	LimitRejectedUsers  []model.UserCount                   `json:"limit_rejected_users"`
	ConcurrencyLimits   map[string]int                      `json:"concurrency_limits"`
	ConcurrencyTiers    []operation_setting.ConcurrencyTier `json:"concurrency_tiers"`
	UserLimits          []UserConcurrencyOverride           `json:"user_limits"`
	Pool                service.EnginePool                  `json:"pool"`
}

// capacityVendor is the vendor the capacity view is narrowed to, one of the
// pool's providers, or empty for every vendor.
func capacityVendor(c *gin.Context) string {
	vendor := c.Query("vendor")
	if slices.Contains(service.PoolProviders, vendor) {
		return vendor
	}
	return ""
}

func GetCapacityInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxLogDays, func(r model.InsightsRange) (*CapacityResponse, error) {
		// Capacity shows the pool's totals, which change slowly, so it takes the
		// last read of up to two minutes rather than waiting on the engine. The
		// first read after a start still waits; it runs while the database works.
		poolDone := make(chan service.EnginePool, 1)
		go func() { poolDone <- service.RecentEnginePool(2 * time.Minute) }()
		vendor := capacityVendor(c)
		insights, err := cachedRead("capacity", r, func(r model.InsightsRange) (*model.CapacityInsights, error) {
			return model.GetCapacityInsights(r, vendor)
		}, vendor)
		if err != nil {
			return nil, err
		}
		response := &CapacityResponse{
			CapacityInsights:  insights,
			InFlightUsers:     []LiveUserConcurrency{},
			ConcurrencyLimits: operation_setting.GetTokenSetting().ConcurrencyLimits,
			ConcurrencyTiers:  operation_setting.GetTokenSetting().ConcurrencyTiers,
		}
		inFlight := middleware.UserConcurrencySnapshot()
		overrides := operation_setting.GetTokenSetting().UserConcurrencyLimits
		ids := make([]int, 0, len(inFlight)+len(overrides))
		for id := range inFlight {
			ids = append(ids, id)
		}
		for key := range overrides {
			if id, err := strconv.Atoi(key); err == nil {
				ids = append(ids, id)
			}
		}
		users, err := model.InsightsUsers(ids)
		if err != nil {
			return nil, err
		}
		for id, count := range inFlight {
			user := users[id]
			if user.Role >= common.RoleAdminUser {
				continue
			}
			response.InFlight += count
			limit, source := operation_setting.EffectiveUserConcurrencyLimit(id, user.Group,
				func() float64 { return model.CachedUserPaidMoney(id) })
			response.InFlightUsers = append(response.InFlightUsers, LiveUserConcurrency{
				UserRef:     model.UserRef{UserID: id, Username: user.Username},
				InFlight:    count,
				Limit:       limit,
				LimitSource: source,
			})
		}
		response.UserLimits = []UserConcurrencyOverride{}
		for key, limit := range overrides {
			id, err := strconv.Atoi(key)
			if err != nil {
				continue
			}
			user := users[id]
			response.UserLimits = append(response.UserLimits, UserConcurrencyOverride{
				UserRef:    model.UserRef{UserID: id, Username: user.Username},
				Group:      user.Group,
				Limit:      limit,
				GroupLimit: operation_setting.GetUserConcurrencyLimit(user.Group),
				InFlight:   inFlight[id],
			})
		}
		slices.SortFunc(response.UserLimits, func(a, b UserConcurrencyOverride) int { return cmp.Compare(a.UserID, b.UserID) })
		slices.SortFunc(response.InFlightUsers, func(a, b LiveUserConcurrency) int {
			return cmp.Or(cmp.Compare(b.InFlight, a.InFlight), cmp.Compare(a.UserID, b.UserID))
		})
		response.LimitRejections, response.LimitRejectedUsers, err = model.ReadUserConcurrencyRejections(r.Start, r.End)
		if err != nil {
			return nil, err
		}
		for _, point := range response.LimitRejections {
			response.LimitRejectionTotal += point.Count
		}
		response.Pool = <-poolDone
		return response, nil
	})
}

// FinanceResponse adds what Claude cost at official prices beside what
// new-api charged for it, and what each plan's account serves in a week.
type FinanceResponse struct {
	*model.FinanceInsights
	EngineCost service.EngineDailyCost `json:"engine_cost"`
	// MatchedOfficialUSD and MatchedClaudeUSD cover the days the engine
	// reported; OfficialPerUSD is their ratio, the official-price cost of one
	// dollar new-api charged for Claude.
	MatchedOfficialUSD float64                   `json:"matched_official_usd"`
	MatchedClaudeUSD   float64                   `json:"matched_claude_usd"`
	OfficialPerUSD     float64                   `json:"official_per_usd"`
	Plans              []service.EnginePlanValue `json:"plans"`
	PlansError         string                    `json:"plans_error,omitempty"`
	// PlanAccounts counts every pool account by plan, for what the pool costs.
	// It is the pool as the engine reported it at PlanAccountsObservedAt (unix
	// ms, 0 without a report): the engine keeps no history of accounts added
	// or removed, so what the pool cost earlier in the range is not known.
	// Accounts outside every group have an empty vendor.
	PlanAccounts           []service.EnginePlanCount `json:"plan_accounts"`
	PlanAccountsObservedAt int64                     `json:"plan_accounts_observed_at_ms"`
	// PlanUsage is what each plan's accounts served at official prices over the
	// range, from the engine's per-credential usage. Absent on an engine that
	// predates the endpoint; PlanUsageError holds a failed read or a pool that
	// did not read, so the join could not be made.
	PlanUsage      *service.EnginePlanUsage `json:"plan_usage,omitempty"`
	PlanUsageError string                   `json:"plan_usage_error,omitempty"`
	// StartTime and EndTime are the range; MatchedSince is where the days the
	// engine reported begin, so a cost over time covers the same span.
	StartTime    int64 `json:"start_time"`
	EndTime      int64 `json:"end_time"`
	MatchedSince int64 `json:"matched_since"`
	// USDExchangeRate is yuan per US dollar. Customers pay ¥1 for each
	// quota dollar, so new-api's charge is in yuan; this converts it to the
	// dollars the engine's cost and the account prices are in.
	USDExchangeRate float64 `json:"usd_exchange_rate"`
}

func GetFinanceInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxDays, func(r model.InsightsRange) (*FinanceResponse, error) {
		engineDone := make(chan service.EngineDailyCost, 1)
		go func() { engineDone <- service.FetchEngineDailyCost(r.Start, r.End, r.Offset) }()
		// Calibrated capacities change slowly, so the last read of the pool
		// serves, as on the capacity view.
		poolDone := make(chan service.EnginePool, 1)
		go func() { poolDone <- service.RecentEnginePool(2 * time.Minute) }()
		// The engine's usage per credential is a live read like the two above,
		// so it is fetched beside them and kept out of cachedRead.
		usageDone := make(chan service.EngineCredentialUsage, 1)
		go func() { usageDone <- service.FetchEngineCredentialUsage(r.Start*1000, r.End*1000) }()
		insights, err := cachedRead("finance", r, model.GetFinanceInsights)
		if err != nil {
			return nil, err
		}
		response := &FinanceResponse{FinanceInsights: insights, EngineCost: <-engineDone}
		official, charged := service.MatchClaudeCost(insights.Daily, response.EngineCost)
		response.MatchedOfficialUSD, response.MatchedClaudeUSD = official, charged
		response.StartTime, response.EndTime = r.Start, r.End
		response.USDExchangeRate = operation_setting.USDExchangeRate
		response.MatchedSince = service.MatchedSince(r.Start, r.End, response.EngineCost)
		if charged > 0 {
			response.OfficialPerUSD = official / charged
		}
		pool := <-poolDone
		response.Plans = service.EnginePlanValues(pool.Accounts)
		response.PlanAccounts = service.EnginePlanCounts(pool)
		response.PlanAccountsObservedAt = pool.ObservedAt
		response.PlansError = cmp.Or(pool.Error, pool.EstimateError)
		usage := <-usageDone
		if usage.Configured && !usage.Unsupported {
			switch {
			case usage.Error != "":
				response.PlanUsageError = usage.Error
			case pool.Error != "":
				response.PlanUsageError = pool.Error
			default:
				planUsage := service.EnginePlanUsageByCredential(pool.Accounts, usage, r.Start*1000)
				response.PlanUsage = &planUsage
			}
		}
		return response, nil
	})
}

func GetRiskInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxRiskDays, settledRead("risk", model.GetRiskInsights))
}

// GetKeyInsights answers the keys view: each API key's requests, failures and
// spend over the range, from the hourly rollups.
func GetKeyInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxLogDays, settledRead("keys", model.GetKeyInsights))
}

// GetCustomerInsights answers the customers view: the range's biggest customers
// with their history, the concentration of spending, and the churn watch list.
// It reads up to a year, like the activity view whose tab shows it.
func GetCustomerInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxDays, settledRead("customers", model.GetCustomerInsights))
}

// GetPersonaInsights answers the personas view: the customer personas kept in
// the admin remarks, with each customer's spend over the last 30 days. It reads
// the remarks live, so it is not kept as a settled answer.
func GetPersonaInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxDays, model.GetPersonaInsights)
}

// GetExperienceInsights answers the experience view: the money customers spent
// on refused, failed and misbilled requests, and the reports and replies that
// followed. It reads up to InsightsMaxLogDays; the request logs it scans are
// bounded inside the view (model.GetExperienceInsights).
func GetExperienceInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxLogDays, settledRead("experience", model.GetExperienceInsights))
}

// GetCampaignInsights answers the campaigns view: what each way of winning a
// customer cost, and what the people it reached paid afterwards. It reads
// accounts, plans, orders and the audit log, like the channels view.
func GetCampaignInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxDays, settledRead("campaigns", model.GetCampaignInsights))
}

func GetGrowthInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxDays, settledRead("growth", model.GetGrowthInsights))
}

// ActivityResponse adds what the engine recorded at official prices beside
// the quota new-api charged: Claude's cost, and every model's.
type ActivityResponse struct {
	*model.ActivityInsights
	EngineCost  service.EngineDailyCost `json:"engine_cost"`
	EngineTotal service.EngineDailyCost `json:"engine_total"`
	// USDExchangeRate is yuan per US dollar, as on the funds view: new-api's
	// charge is in yuan.
	USDExchangeRate float64 `json:"usd_exchange_rate"`
}

func GetActivityInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxDays, func(r model.InsightsRange) (*ActivityResponse, error) {
		engineDone := make(chan service.EngineDailyCost, 1)
		go func() { engineDone <- service.FetchEngineDailyCost(r.Start, r.End, r.Offset) }()
		totalDone := make(chan service.EngineDailyCost, 1)
		go func() { totalDone <- service.FetchEngineDailyTotal(r.Start, r.End, r.Offset) }()
		insights, err := cachedRead("activity", r, model.GetActivityInsights)
		if err != nil {
			return nil, err
		}
		return &ActivityResponse{
			ActivityInsights: insights,
			EngineCost:       <-engineDone,
			EngineTotal:      <-totalDone,
			USDExchangeRate:  operation_setting.USDExchangeRate,
		}, nil
	})
}

// maxInsightModels bounds the models query parameter; the site sells far
// fewer models than this.
const (
	maxInsightModels   = 100
	maxInsightModelLen = 128
)

// insightsModels reads the comma-separated models query parameter. Blank
// entries are dropped; an absent parameter selects every model.
func insightsModels(c *gin.Context) ([]string, bool) {
	var models []string
	for _, name := range strings.Split(c.Query("models"), ",") {
		name = strings.TrimSpace(name)
		if name == "" || slices.Contains(models, name) {
			continue
		}
		models = append(models, name)
	}
	if len(models) > maxInsightModels || slices.ContainsFunc(models, func(name string) bool {
		return len(name) > maxInsightModelLen
	}) {
		common.ApiErrorT(c, "Invalid parameters")
		return nil, false
	}
	return models, true
}

func GetQualityInsights(c *gin.Context) {
	models, ok := insightsModels(c)
	if !ok {
		return
	}
	serveInsights(c, model.InsightsMaxLogDays, settledRead("quality", func(r model.InsightsRange) (*model.QualityInsights, error) {
		return model.GetQualityInsights(r, models)
	}, models...))
}

// GetModelBehavior serves the model-behavior view: per model and day, how long
// its answers, its thinking and its first token are, the upstream errors it
// returned and the cache it read, with the days that moved past a threshold.
func GetModelBehavior(c *gin.Context) {
	models, ok := insightsModels(c)
	if !ok {
		return
	}
	serveInsights(c, model.InsightsMaxLogDays, settledRead("model-behavior", func(r model.InsightsRange) (*model.ModelBehavior, error) {
		return model.GetModelBehavior(r, models)
	}, models...))
}

// ChannelResponse adds the site's exchange rate to the channel view: revenue
// is in yuan, fees in US dollars.
type ChannelResponse struct {
	*model.ChannelInsights
	USDExchangeRate float64 `json:"usd_exchange_rate"`
}

func GetChannelInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxDays, func(r model.InsightsRange) (*ChannelResponse, error) {
		insights, err := cachedRead("channels", r, model.GetChannelInsights)
		if err != nil {
			return nil, err
		}
		return &ChannelResponse{ChannelInsights: insights, USDExchangeRate: operation_setting.USDExchangeRate}, nil
	})
}

// GetChannelCacheInsights serves the cache view on its own: each billing
// group's input-weighted cache rate by channel, without the rest of the
// upstream view.
func GetChannelCacheInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxDays, func(r model.InsightsRange) (*model.ChannelCacheInsights, error) {
		return cachedRead("channel-cache", r, model.GetChannelCacheInsights)
	})
}

// SetChannelCosts replaces the fees paid to promotion channels.
func SetChannelCosts(c *gin.Context) {
	var request struct {
		Costs []model.ChannelCost `json:"costs"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SaveChannelCosts(request.Costs); err != nil {
		common.ApiError(c, err)
		return
	}
	forgetSettledInsights()
	common.ApiSuccess(c, nil)
}

// SetIPCosts replaces the recorded egress IP costs.
func SetIPCosts(c *gin.Context) {
	var request struct {
		Costs []model.IPCost `json:"costs"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SaveIPCosts(request.Costs); err != nil {
		common.ApiError(c, err)
		return
	}
	forgetSettledInsights()
	common.ApiSuccess(c, nil)
}

// SetCommissionExempt replaces the accounts whose commission is not a cost.
func SetCommissionExempt(c *gin.Context) {
	var request struct {
		UserIDs []int `json:"user_ids"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SaveCommissionExempt(request.UserIDs); err != nil {
		common.ApiError(c, err)
		return
	}
	forgetSettledInsights()
	common.ApiSuccess(c, nil)
}

// SetPaymentFeeRates replaces what each payment method's processor keeps; an
// empty list restores the measured defaults.
func SetPaymentFeeRates(c *gin.Context) {
	var request struct {
		Rates []model.PaymentFeeRate `json:"rates"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SavePaymentFeeRates(request.Rates); err != nil {
		common.ApiError(c, err)
		return
	}
	forgetSettledInsights()
	common.ApiSuccess(c, nil)
}

// GetUpstreamInsights compares the channels requests went to.
func GetUpstreamInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxLogDays, settledRead("upstream", model.GetUpstreamInsights))
}

// GetUpstreamRunway answers how long each upstream account's balance lasts at
// the pace of the trailing seven days. It takes no range: the balances are what
// the channels hold now, and the bill window ends now.
func GetUpstreamRunway(c *gin.Context) {
	result, err := model.GetUpstreamRunway(time.Now().Unix())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

// SetUpstreamFees replaces the monthly fees of channels whose upstream bill
// cannot be read, such as subscription accounts.
func SetUpstreamFees(c *gin.Context) {
	var request struct {
		Fees map[int]float64 `json:"fees"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.SaveUpstreamFees(request.Fees); err != nil {
		common.ApiError(c, err)
		return
	}
	forgetSettledInsights()
	common.ApiSuccess(c, nil)
}

func GetBusinessInsights(c *gin.Context) {
	serveInsights(c, model.InsightsMaxLogDays, settledRead("business", model.GetBusinessInsights))
}

// GetEnginePool returns corecode-engine's groups and accounts, live. It takes
// no range: the engine reports its current state.
func GetEnginePool(c *gin.Context) {
	common.ApiSuccess(c, service.FetchEnginePool())
}

// SetEngineSubscriptionRenewal records the billing date an operator read for
// one provider organization in the engine; an empty renews_on removes it.
func SetEngineSubscriptionRenewal(c *gin.Context) {
	var request struct {
		RenewsOn         string `json:"renews_on"`
		OrganizationName string `json:"organization_name"`
	}
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := service.SetEngineSubscriptionRenewal(c.Request.Context(), c.Param("organization_uuid"), request.RenewsOn, request.OrganizationName); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// SetEngineCredentialWeight sets an engine account's manual weight from the
// pool page: a whole number from 1 to 100, or null for the default of 50.
func SetEngineCredentialWeight(c *gin.Context) {
	groupID, groupErr := strconv.Atoi(c.Param("group_id"))
	credentialID, credentialErr := strconv.Atoi(c.Param("credential_id"))
	var request struct {
		Weight *int `json:"weight"`
	}
	if groupErr != nil || credentialErr != nil || groupID <= 0 || credentialID <= 0 ||
		common.DecodeJson(c.Request.Body, &request) != nil ||
		(request.Weight != nil && (*request.Weight < 1 || *request.Weight > 100)) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if err := service.SetEngineCredentialWeight(c.Request.Context(), groupID, credentialID, request.Weight); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// ConsumeEngineResetCredit redeems one quota reset credit of an engine
// account. The body names the kind (full, partial, or empty to let the
// provider pick) and the client's idempotency key, which a retry after an
// unknown outcome reuses so the engine answers for the same redemption.
func ConsumeEngineResetCredit(c *gin.Context) {
	groupID, groupErr := strconv.Atoi(c.Param("group_id"))
	credentialID, credentialErr := strconv.Atoi(c.Param("credential_id"))
	var request struct {
		Kind           string `json:"kind"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if groupErr != nil || credentialErr != nil || groupID <= 0 || credentialID <= 0 ||
		common.DecodeJson(c.Request.Body, &request) != nil ||
		!slices.Contains([]string{"", "full", "partial"}, request.Kind) || len(request.IdempotencyKey) != 36 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	result, err := service.ConsumeEngineResetCredit(c.Request.Context(), groupID, credentialID, request.Kind, request.IdempotencyKey)
	if err == nil {
		common.ApiSuccess(c, result)
		return
	}
	if errors.Is(err, service.ErrEngineControlNotConfigured) {
		common.ApiError(c, err)
		return
	}
	var engineErr *service.EngineHTTPError
	if !errors.As(err, &engineErr) {
		// No answer from the engine: the redemption may have been sent.
		common.ApiErrorStatus(c, http.StatusOK, common.NewMessage("The reset outcome is unknown. Try again to check the same redemption."), gin.H{"code": "RESET_CREDIT_OUTCOME_UNKNOWN"})
		return
	}
	message := map[string]string{
		"RESET_CREDIT_UNAVAILABLE":        "No reset credit of this kind is available.",
		"RESET_CREDIT_PREPARATION_FAILED": "The reset could not be prepared; no credit was used. Try again later.",
		"RESET_CREDIT_REJECTED":           "The provider rejected the reset credit.",
		"RESET_CREDIT_OUTCOME_UNKNOWN":    "The reset outcome is unknown. Try again to check the same redemption.",
		"CREDENTIAL_SUSPENDED":            "The account is suspended.",
	}[engineErr.Code]
	if message == "" {
		message = "The reset failed."
	}
	common.ApiErrorStatus(c, http.StatusOK, common.NewMessage(message), gin.H{"code": engineErr.Code})
}

// GetPoolOutlook returns the Claude pool's quota over the next 5 hours, 24
// hours and 7 days, with and without its resets, against each demand
// forecast. It takes no range: the engine reports its current state.
func GetPoolOutlook(c *gin.Context) {
	common.ApiSuccess(c, service.FetchPoolOutlook())
}

// GetPoolUsage returns one provider's use on new-api and gpt-load over the
// last hour to the last week, with a forecast. It takes no range.
func GetPoolUsage(c *gin.Context) {
	provider := c.DefaultQuery("provider", model.VendorClaude)
	if !slices.Contains(service.PoolProviders, provider) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	usage, err := service.FetchPoolUsage(provider)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, usage)
}

// GetUserSpendInsights returns each customer's use over the last `hours`
// (one of service.UserSpendWindowHours, 24 by default): new-api's charge and
// gpt-load's cost shared out to them, with their balance and what they paid.
func GetUserSpendInsights(c *gin.Context) {
	hours, err := strconv.ParseInt(c.DefaultQuery("hours", "24"), 10, 64)
	if err != nil || !slices.Contains(service.UserSpendWindowHours, hours) {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	spend, err := service.FetchUserSpend(hours)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, spend)
}

// GetDayProfile returns how a typical day's requests spread over its UTC
// hours, which the dashboard uses to mark and project the days a range covers
// only in part. It is read once per hour.
func GetDayProfile(c *gin.Context) {
	profile, err := model.CachedDayProfile(time.Now().Unix())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, profile)
}

// TestSiteInsightsDigest sends the digest for yesterday to the saved Feishu
// bot now, so an admin can check the bot and the figures.
func TestSiteInsightsDigest(c *gin.Context) {
	if strings.TrimSpace(operation_setting.GetSiteInsightsDigestSetting().FeishuWebhook) == "" {
		common.ApiErrorT(c, "Save a Feishu webhook first.")
		return
	}
	if err := service.SendSiteInsightsDigestNow(time.Now()); err != nil {
		common.ApiErrorT(c, "Feishu did not accept the message: {{error}}", map[string]any{"error": err.Error()})
		return
	}
	common.ApiSuccessT(c, "Test message sent.", nil)
}
