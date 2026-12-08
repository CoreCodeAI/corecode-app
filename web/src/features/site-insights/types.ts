/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
// Mirrors the Go types in model/site_insights*.go and
// controller/site_insights.go.

export type NamedCount = { name: string; count: number }
export type UserRef = { user_id: number; username: string }
export type CountPoint = { at: number; count: number }

/**
 * Why a failed request failed, as the rollup files it. engine_concurrency,
 * engine_limit and engine_budget are the pool engine's own 429s (a
 * credential's concurrency; a group, global or key cap or the access key's
 * rate; a credential's request rate, quota budget or a missing quota
 * observation); upstream_rate_limit is every other 429. upstream_auth is a
 * 401, 402 or 403 the upstream returned, a channel fault. no_channel is a
 * customer request no channel of their group serves. A server may send a
 * name not listed here; it reads as its raw name.
 */
export type ErrorCategory =
  | 'engine_concurrency'
  | 'engine_limit'
  | 'engine_budget'
  | 'upstream_rate_limit'
  | 'upstream_overloaded'
  | 'upstream_auth'
  | 'upstream_error'
  | 'client_error'
  | 'no_channel'
  | 'other'

/**
 * How the async tasks (images, video) submitted in the range stand now.
 * Every user's tasks, root included. failed includes timed_out; running is
 * any task not yet succeeded or failed, stalled those of them submitted 30
 * minutes or more before now. failure_rate = failed / (succeeded + failed),
 * 0..1. finish_*_s: seconds from submission to finish, successes only.
 * reasons: the five most common failure reasons.
 */
export type TaskOutcome = {
  /** Set on a per-model row; absent on the total and channel rows. */
  model?: string
  /** Set on a per-channel row; absent on the total and model rows. */
  channel_id?: number
  submitted: number
  succeeded: number
  failed: number
  timed_out: number
  running: number
  stalled: number
  failure_rate: number
  finish_p50_s: number
  finish_p95_s: number
  reasons: NamedCount[] | null
}

/**
 * The quality view's tasks: tasks-table rows submitted in [start, end), at
 * most 50,000, earliest first (truncated when cut). The model filter does
 * not narrow it. Lists are by submitted, largest first.
 */
export type TaskOutcomes = {
  total: TaskOutcome
  models: TaskOutcome[] | null
  channels: TaskOutcome[] | null
  truncated: boolean
}

/** Tasks submitted on a channel in one day or hour, by how they stand now; absent when 0. */
export type UpstreamTaskCounts = {
  task_submitted?: number
  task_succeeded?: number
  task_failed?: number
  task_running?: number
}

/**
 * Requests turned away before any channel was tried. no_channel: customers'
 * (not root's or staff's) requests no channel of their group serves; they are
 * also in requests, errors and error_categories. risk_gate: requests the risk gate
 * blocked (observe-mode hits excluded), every user; they are not in
 * requests. risk_gate_stages: risk_gate by stage, largest first.
 */
export type QualityRefusals = {
  no_channel: number
  /**
   * no_channel by the group and model asked for, most first, and the users
   * who asked most. Only hours stored since the split was kept carry it:
   * no_channel_split is how many of no_channel they account for. Absent
   * before the server's release.
   */
  no_channel_by?: { group: string; model: string; count: number }[] | null
  no_channel_users?: (UserRef & { count: number })[] | null
  no_channel_split?: number
  risk_gate: number
  risk_gate_stages: NamedCount[] | null
}

/**
 * Hourly series for ranges of 3 days or less. hour is the UTC hour start, as
 * CapacityHour.hour; each series has every hour of the range, zero-filled,
 * oldest first, except UpstreamHour (one row per hour and channel with
 * traffic or cost).
 */
/** One day or hour of a vendor's first-response time; requests are the streamed requests it holds. */
export type TTFTPoint = {
  start: number
  requests: number
  ttft_p50_ms: number
  ttft_p95_ms: number
}

/** One day or hour of a vendor's requests and failed requests; start is unix seconds. */
export type VendorTrendPoint = {
  start: number
  requests: number
  errors: number
}

export type VendorTrend = {
  vendor: string
  daily: VendorTrendPoint[] | null
  hourly?: VendorTrendPoint[] | null
}

export type TTFTSeries = {
  vendor: string
  daily: TTFTPoint[] | null
  hourly?: TTFTPoint[] | null
}

export type QualityHour = {
  hour: number
  requests: number
  errors: number
  error_rate: number
  ttft_p50_ms: number
  ttft_p95_ms: number
  /** The requests the service could have served; absent on an hour stored before categories. */
  service_requests?: number
  /** The failed requests the service caused: no-channel refusals and 4xx left out. */
  service_errors?: number
}

/** Charges as FinanceInsights.daily's fields of the same names. */
export type FinanceHour = {
  hour: number
  topup: number
  subscription: number
  consumption_usd: number
  root_consumption_usd: number
}

export type ActivityHour = {
  hour: number
  active_users: number
  requests: number
  /** Quota dollars, which customers pay ¥1 each for, so yuan. */
  quota_usd: number
}

/** By sign-up hour, as GrowthInsights.daily. */
export type GrowthHour = {
  hour: number
  registered: number
  activated: number
  paid: number
}

export type UpstreamHour = UpstreamTaskCounts & {
  hour: number
  channel_id: number
  requests: number
  errors: number
  /** Failed attempts the client caused: 4xx but 401, 402, 403, 404 and 408 (429 never). Hours stored before the server's release read 0 until rebuilt; absent before it. */
  client_errors?: number
  revenue_usd: number
  cost_usd: number
}

export type CapacityHour = {
  hour: number
  requests: number
  errors: number
  /** The site's peak: requests in flight at once on every channel. */
  peak_concurrency: number
  /** The pool's peak: successful requests in flight at once through engine channels only. Planned for rollup version 5; not sent yet. */
  pool_peak?: number
  engine_rejections: number
  upstream_rate_limits: number
  /** The requests the service could have served; absent on an hour stored before categories that failed. */
  service_requests?: number
  /** The failed requests the service caused: no-channel refusals and the customers' 4xx left out. */
  service_errors?: number
}

export type EngineQuotaWindow = {
  id: string
  label: string
  scope: string
  /** Provider usage as a ratio; null is unknown, zero is unused. */
  utilization: number | null
  reset_at_ms: number | null
  observed_at_ms: number | null
  state: string
}

export type EngineAccount = {
  credential_id: number
  group_id: number
  group: string
  email_mask: string
  plan: string
  tier: string
  status: string
  /** Usage in percent. */
  five_hour: number
  seven_day: number
  five_hour_reset_ms: number
  seven_day_reset_ms: number
  /** Provider-reported windows; absent before the server's release. */
  quota_windows?: EngineQuotaWindow[]
  cooldown_until_ms: number
  eligible: boolean
  active: number
  sessions: number
  observed_at_ms: number
  observation: string
  successes: number
  failures: number
  last_used_at_ms: number
  last_failure: string
  last_failure_at_ms: number
  five_hour_remaining_usd: number | null
  seven_day_remaining_usd: number | null
  burn_usd_per_hour: number | null
  /** What a full week of the account serves at official prices, as the engine calibrated it; absent before the server's release. */
  seven_day_capacity_usd?: number | null
  /** Weekly quota projected unused at the reset if the last 24 hours' spend rate holds; absent or null without a projection. */
  seven_day_unused_usd?: number | null
  /** The provider organization; seats of one team share it. Absent before the server's release. */
  organization?: string
  /** Keys the renewal date an operator enters for the organization. */
  organization_uuid?: string
  /** The provider's word for the subscription, such as active. */
  subscription_status?: string
  /** confirmed when the provider reported the renewal or an operator entered it, estimated when the engine counted it. */
  subscription_state?: string
  /** When the subscription next renews; 0 or absent without a date. */
  subscription_period_end_ms?: number
  /** Usable quota reset credits, one entry per credit; absent from an engine before them. */
  reset_credits?: EngineResetCredit[]
  /** The account's size relative to the pool, by which quota_balanced scales its headroom; null while the engine does not know it, absent before the server's release. */
  capacity_weight?: number | null
  /** The account's manual weight, 1 to 100, 50 when none is set; quota_balanced scales its headroom by weight / 50. Absent before the server's release. */
  weight?: number
}

/**
 * One quota reset credit. A full Claude credit also clears the overall weekly
 * limit; a partial one clears the 5-hour and a model's weekly limit only. The
 * kind is empty when the provider does not say.
 */
export type EngineResetCredit = {
  expires_at_ms?: number | null
  kind?: 'full' | 'partial' | ''
}

export type EngineResetResult = {
  status: string
  windows_reset: number
  observation_pending: boolean
  replayed: boolean
}

export type EngineGroup = {
  id: number
  name: string
  /** The engine channel, such as claude or codex; Claude groups come first. */
  channel: string
  /** The vendor new-api sells the channel under; absent before the server's release. */
  provider?: string
  enabled: boolean
  in_flight: number
  /** 0 means no group limit. */
  effective_limit: number
  override_limit: number | null
  accounts: number
  eligible: number
  slots: number
  counts: Record<string, number> | null
  quota_budget: boolean
  five_hour_budget: number
  seven_day_budget: number
}

export type EngineHorizon = {
  remaining_usd: number
  remaining_low_usd: number
  remaining_high_usd: number
  capacity_usd: number
  counted: number
  unknown: number
}

export type EnginePool = {
  configured: boolean
  error?: string
  observed_at_ms: number
  credential_concurrency: number
  five_hour_budget: number
  seven_day_budget: number
  eligible_accounts: number
  effective_slots: number
  in_flight: number
  groups: EngineGroup[]
  accounts: EngineAccount[]
  five_hour_estimate: EngineHorizon | null
  week_estimate: EngineHorizon | null
  refills: { credential_id: number; at_ms: number; adds_usd: number }[]
  /** Weekly quota the counted accounts will not spend before their resets; absent or null before the engine's projection. */
  week_unused?: { usd: number; counted: number } | null
  /** Absent before the server's release, null without an estimate. */
  runway?: EngineRunway | null
  estimate_error?: string
}

/** One channel's quota supply against the last 24 hours' demand. */
export type EngineRunway = {
  channel: string
  burn_usd_per_hour: number
  /** Used since each account's weekly reset, per hour: a check on burn. */
  week_to_date_usd_per_hour: number
  /** What the weekly resets bring back per hour. */
  sustainable_usd_per_hour: number
  /** The most fresh 5-hour windows serve in an hour. */
  peak_usd_per_hour: number
  week_remaining_usd: number
  week_capacity_usd: number
  /** Demand over sustainable supply; under 1 the pool keeps up. */
  week_load: number
  /** Demand against drawable quota over a window; absent before the server's release. */
  supply_windows?: EngineRunwaySupply[] | null
  /** Over horizon_hours: hours with no quota, and the share served. */
  short_hours: number
  served_share: number
  horizon_hours: number
  /** The least quota left over the horizon, and when. */
  lowest_usd: number
  lowest_hours: number
  /** When the first gap starts and how long it lasts; null without one. */
  week_hours: number | null
  first_short_hours: number | null
  counted: number
  unknown: number
  /** Quota left at each whole hour from now through the horizon. */
  curve?: number[] | null
  /** Hours of use the daily shape is drawn from; 0 projects demand flat. */
  profile_hours?: number
  peak_hour_usd_per_hour?: number
  growth_per_day?: number
  /** The trend's demand averaged over the next week. */
  expected_usd_per_hour?: number
  /** The largest multiple of demand served for 7 days without a gap. */
  headroom_scale?: number | null
  /** Demand growing on, and the 10th and 90th percentile demand. */
  trend?: EngineRunwayScenario | null
  low?: EngineRunwayScenario | null
  high?: EngineRunwayScenario | null
  band_forecasts?: number
  /** Accounts of one plan that would close the gap; absent before the server's release. */
  addition?: EngineRunwayAddition | null
  /** Each Team tier sized the same way, Team Tier 1 first; absent before the server's release. */
  additions?: EngineRunwayAddition[] | null
}

/** One window of the projection: its demand, what it can draw on, and what
 * it leaves unserved. supply_usd is week_remaining_usd plus the quota the
 * weekly resets inside the window bring back. */
export type EngineRunwaySupply = {
  hours: number
  demand_usd: number
  refill_usd: number
  supply_usd: number
  short_usd: number
}

export type EngineRunwayScenario = {
  demand_scale: number
  short_hours: number
  served_share: number
  week_hours: number | null
  first_short_hours: number | null
  curve: number[] | null
}

/** How many accounts of one plan the Claude pool needs added. */
export type EngineRunwayAddition = {
  plan: string
  tier: string
  /** One account's weekly capacity up to its budget line. */
  week_usd: number
  budget_percent: number
  measured: number
  /**
   * Accounts for a weekly load of 100% at the expected demand (the trend
   * averaged over the next week), and at the band's ends of it. Absent from
   * servers before the expected demand.
   */
  for_expected?: number
  for_low?: number | null
  for_high?: number | null
  /** Accounts for a weekly load of 100% now, and at the trend's demand in 7 days. */
  for_load: number
  for_trend: number
  /** Accounts for no gap in the next 7 days as demand follows the trend; null when even 30 do not. */
  for_week: number | null
}

/** The vendors the pool tab switches between, Claude first. */
/** The windows the outlook reports, in hours. */
export const OUTLOOK_WINDOWS = [5, 24, 168] as const
export type OutlookWindowHours = (typeof OUTLOOK_WINDOWS)[number]

/** The demand forecasts the outlook runs the pool under. */
export const OUTLOOK_MODELS = [
  'linear_1h',
  'linear_12h',
  'linear_24h',
  'history',
  'smart',
] as const
export type OutlookModelId = (typeof OUTLOOK_MODELS)[number]

/**
 * The Claude pool's quota over the next 5 hours, 24 hours and 7 days: what
 * the accounts hold, what their resets bring back, and whether that meets
 * demand under each forecast. Dollars are the pool estimate's.
 */
export type EngineOutlook = {
  configured: boolean
  error?: string
  channel: string
  observed_at_ms: number
  counted: number
  unknown: number
  week_capacity_usd: number
  five_hour_capacity_usd: number
  /** What the weekly resets bring back per hour. */
  sustainable_usd_per_hour: number
  /** The most fresh 5-hour windows serve in an hour. */
  peak_usd_per_hour: number
  /** One entry per window, shortest first. */
  remaining: EngineOutlookRemaining[]
  resets: EngineOutlookReset[]
  /** Hours from now of each curve point. */
  sample_hours: number[]
  models: EngineOutlookModel[]
  growth_per_day: number
  /**
   * The latest hours' level over the last week's, which the smart model
   * starts from and fades within a day. Absent from servers released before
   * the weekly level.
   */
  drift?: number
  /** The multiple the last two hours put on the latest hours' level. */
  momentum: number
  band_forecasts: number
  history_hours: number
  /** Set when gpt-load's recent spend could not be read. */
  usage_error?: string
}

/** The most the pool can spend within a window, whatever the demand. */
export type EngineOutlookRemaining = {
  hours: number
  /** Counting no reset of a window as long as this one or longer. */
  on_hand_usd: number
  five_hour_refill_usd: number
  week_refill_usd: number
  with_resets_usd: number
}

export type EngineOutlookReset = {
  credential_id: number
  email_mask: string
  window: 'five_hour' | 'seven_day'
  at_ms: number
  /** What the reset adds if the account spends nothing more before it. */
  adds_usd: number
}

export type EngineOutlookWindow = {
  hours: number
  demand_usd: number
  served_usd: number
  short_usd: number
  short_hours: number
  first_short_hours: number | null
  /** The least the pool could spend at once in the window, and when. */
  lowest_usd: number
  lowest_hours: number
}

export type EngineOutlookBand = {
  scale: number
  windows: EngineOutlookWindow[]
  drawable: number[]
  week_left: number[]
}

export type EngineOutlookAddition = {
  plan: string
  tier: string
  week_usd: number
  five_hour_usd: number
  measured: number
  /** Accounts for a weekly load of 100% at the model's average demand. */
  keep_up: number
  /** Accounts for no unserved demand in 7 days; null above the search. */
  cover_week: number | null
}

/** One demand forecast and the pool run forward under it. */
export type EngineOutlookModel = {
  id: OutlookModelId
  /** False when the model's input could not be read. */
  available: boolean
  rate_usd_per_hour: number
  average_usd_per_hour: number
  peak_usd_per_hour: number
  week_load: number
  windows: EngineOutlookWindow[]
  /** One value per sample: spendable at once, weekly quota left, $/h. */
  drawable: number[]
  week_left: number[]
  demand: number[]
  low: EngineOutlookBand | null
  high: EngineOutlookBand | null
  additions: EngineOutlookAddition[]
}

export const POOL_PROVIDERS = ['claude', 'codex', 'grok', 'gemini'] as const
export type PoolProvider = (typeof POOL_PROVIDERS)[number]

/**
 * One provider's use on both sides. quota is new-api's charge in quota
 * dollars, which customers pay ¥1 each for, so yuan; engine_usd is
 * gpt-load's spend at official prices, the unit the pool's capacity is in.
 */
export type PoolUsage = {
  provider: PoolProvider
  observed_at: number
  usd_exchange_rate: number
  channels: string[]
  engine_configured: boolean
  engine_error?: string
  windows: {
    hours: number
    quota: number
    engine_usd: number
    engine_requests: number
    engine_unpriced: number
  }[]
  /** gpt-load dollars per new-api yuan over the last week; 0 without both. */
  official_per_quota: number
  /** The last 48 clock hours, the last one open. */
  hourly: { hour: number; quota: number; engine_usd: number }[]
  forecast: {
    next_5h_usd: number
    next_24h_usd: number
    next_24h_trend_usd: number
    next_24h_low_usd: number | null
    next_24h_high_usd: number | null
    next_5h_quota: number
    next_24h_quota: number
    profile_hours: number
    growth_per_day: number
    band_forecasts: number
  }
}

/**
 * How many of a view's stored hours are still on the rollup's earlier
 * definition, being rebuilt while their logs last. Planned with rollup
 * version 5; absent until then, and absent means none.
 */
export type StaleHours = { stale_hours?: number }

/**
 * The earliest request log the rollups read, unix seconds, on every
 * hour-based view. An hour or day that ends before it has no data, not zero.
 * 0 means there are no logs; absent before the server's release.
 */
export type LogsSince = { logs_since?: number | null }

export type CapacityInsights = StaleHours & {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  /** Customers' requests (root and staff left out). */
  requests: number
  errors: number
  /** The site's peak: requests in flight at once on every channel. */
  peak_concurrency: number
  peak_at: number
  /** The pool's peak: successful requests in flight at once through engine channels only, unix seconds for its time. Planned for rollup version 5; not sent yet. */
  pool_peak?: number
  pool_peak_at?: number
  /** Every try, a retry on another channel included, and the tries that failed. Planned for rollup version 5; not sent yet. */
  attempts?: number
  attempt_errors?: number
  peak_rpm: number
  peak_rpm_at: number
  /** Names are ErrorCategory values. */
  error_categories: NamedCount[]
  hourly: CapacityHour[]
  user_peaks: (UserRef & {
    peak: number
    peak_at: number
    requests: number
  })[]
  truncated: boolean
  in_flight: number
  in_flight_users: (UserRef & {
    in_flight: number
    limit: number
    limit_source: 'user' | 'tier' | 'group'
  })[]
  user_limits: (UserRef & {
    group: string
    limit: number
    group_limit: number
    in_flight: number
  })[]
  limit_rejections: CountPoint[]
  limit_rejection_total: number
  limit_rejected_users: (UserRef & { count: number })[] | null
  concurrency_limits: Record<string, number> | null
  concurrency_tiers: { min_paid: number; limit: number }[] | null
  pool: EnginePool
}

export type BalanceUser = UserRef & { balance_usd: number }

/**
 * What running plans owe now: plans with status active and start <= now <
 * end, root's and staff's left out. A point in time: never compare it with the previous
 * period. at: unix seconds (now). deferred_value, in the payment currency
 * (yuan): each paid (order or balance) plan's matched price times the share
 * of its time not yet run; a balance plan is valued at the wallet price as
 * of the range's end. unmatched: running paid plans with no order found
 * (they add 0). *_quota_left_usd: quota dollars left on never-resetting
 * plans with a total; *_period_left_usd: this period's remainder on
 * resetting plans.
 */
export type PlanLiability = {
  at: number
  deferred_value: number
  paid_plans: number
  paid_users: number
  unmatched: number
  gift_plans: number
  unlimited: number
  paid_quota_left_usd: number
  gift_quota_left_usd: number
  paid_period_left_usd: number
  gift_period_left_usd: number
}

/**
 * One plan's movement, running plans first. As of now: running_*,
 * expiring_7d*, deferred_value. Over the range: sold (paid plans started in
 * it), renewed (part of sold whose buyer held the same plan ending no more
 * than 7 days before), gifted (admin or affiliate gift plans started in it),
 * expired (paid plans that ended in it, cancelled included).
 * finished_used_share (0..1): quota used over quota granted by the paid,
 * never-resetting plans with a total that ended in the range (finished_plans
 * of them; 0 with none). price, sold_value, expiring_7d_value and
 * deferred_value are in the payment currency (yuan).
 */
export type PlanBookRow = {
  plan_id: number
  title: string
  price: number
  one_per_user: boolean
  running_paid: number
  running_gifted: number
  sold: number
  sold_value: number
  renewed: number
  gifted: number
  expired: number
  expiring_7d: number
  expiring_7d_value: number
  deferred_value: number
  finished_plans: number
  finished_used_share: number
}

/**
 * Checkouts opened in the range with one payment method, by created desc:
 * top-ups and plan orders (a plan order's top-up twin skipped), wallet-paid
 * ones left out. completion_rate = paid / created, 0..1. pending_stale:
 * pending and opened more than an hour before now. paid_money is in the
 * payment currency (yuan).
 */
export type OrderMethodFunnel = {
  payment_method: string
  created: number
  paid: number
  failed: number
  expired: number
  /** Paid, then refunded: a checkout that completed. Not in paid or paid_money. Absent before the server sent it. */
  refunded?: number
  pending: number
  pending_stale: number
  plan_orders: number
  paid_money: number
  completion_rate: number
}

/**
 * What the billed upstream channels serving one vendor cost over the range,
 * sorted by bill plus fee, largest first. bill_usd: the upstreams' bills in
 * each upstream's quota dollars, compared with revenue one for one. fee_usd:
 * monthly fees over the range, real US dollars. costed_revenue_usd /
 * uncosted_revenue_usd: customers' charge (quota dollars) on channels with
 * a bill or fee / with neither, such as the pool's. oldest_bill_at: unix
 * seconds of the oldest newest bill among its channels, 0 with none:
 * revenue after it is not costed yet. channels: the costed channel ids.
 */
export type VendorUpstreamCost = {
  vendor: string
  bill_usd: number
  fee_usd: number
  costed_revenue_usd: number
  uncosted_revenue_usd: number
  oldest_bill_at: number
  channels: number[] | null
}

/**
 * Customers' use in one billing group (root and staff left out), by consumption
 * desc. group "" means not recorded. tokens: used plus cache read and write.
 * consumption_usd: quota dollars after the group's ratio; list_usd the same
 * over today's ratio (0 with no ratio); ratio: today's group ratio (0 with
 * none). share: 0..1 of consumption. revenue_estimate: recognized revenue
 * times share, in the payment currency (yuan).
 */
/**
 * One row of the group margin view: a customer group, the staff row, or the
 * unattributed row. An allocation, not a measurement. recognized_revenue is in
 * yuan; bill_usd is in quota dollars, one for one; fee_usd is in real US
 * dollars; pool_share maps a vendor to the fraction of its pool account cost
 * the row carries, and each vendor's fractions sum to 1 over the rows.
 */
export type GroupAllocation = {
  group: string
  kind: 'group' | 'staff' | 'unattributed'
  recognized_revenue: number
  bill_usd: number
  fee_usd: number
  pool_share: Record<string, number> | null
}

/**
 * One row of the model margin view: a model's customer use, the staff row, or
 * the unattributed row. An allocation, not a measurement. revenue_usd is what
 * customers (not staff) were charged at the groups' prices, in quota dollars,
 * which is yuan one for one; it is not cash received. costed_revenue_usd is the
 * part served where a cost is known: a billed upstream, a monthly fee or the
 * pool's own accounts. bill_usd is in quota dollars one for one, fee_usd in
 * real US dollars, and pool_share maps a vendor to the fraction of its pool
 * account cost the row carries (fractions sum to 1 over the rows).
 */
export type ModelAllocation = {
  model: string
  kind: 'model' | 'staff' | 'unattributed'
  vendor: string
  requests: number
  revenue_usd: number
  costed_revenue_usd: number
  bill_usd: number
  fee_usd: number
  pool_share: Record<string, number> | null
}

export type GroupConsumption = {
  group: string
  requests: number
  users: number
  tokens: number
  consumption_usd: number
  share: number
  ratio: number
  list_usd: number
  revenue_estimate: number
}

export type FinanceInsights = StaleHours & {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  /** An hour of the range was cut by its row cap, so its revenue and consumption may be short; absent before the server's release. */
  truncated?: boolean
  /** Money paid in the range, yuan. revenue, the top-up and plan parts, methods, daily and hourly count an order when it was paid (its create time on servers that did not record that). */
  revenue: number
  topup_revenue: number
  subscription_revenue: number
  orders: number
  paying_users: number
  methods: { payment_method: string; money: number; count: number }[] | null
  daily: {
    day: number
    topup: number
    subscription: number
    consumption_usd: number
    recognized_revenue?: number
    claude_usd: number
    /** Root's own consumption; absent before the server's release. */
    root_consumption_usd?: number
    /** The day's charge by vendor; absent before the server's release. */
    vendor_usd?: Record<string, number>
  }[]
  /** Customers only; root's own requests are root_consumption_usd. */
  consumption_usd: number
  root_consumption_usd?: number
  gift_consumption_usd?: number
  claude_usd: number
  revenue_per_usd: number
  recognized_revenue?: number
  recognized_wallet_revenue?: number
  recognized_subscription_revenue?: number
  recognized_per_usd?: number
  liability_usd: number
  liability_paid_value?: number
  liability_users: number
  debt_usd: number
  debtors: BalanceUser[]
  top_balances: BalanceUser[]
  adjustments: {
    created_at: number
    operator: string
    target: UserRef
    mode: string
    request_usd: number
    before_usd: number
    after_usd: number
    delta_usd: number
    success: boolean
    has_snapshot: boolean
  }[]
  adjustment_net_usd: number
  /** Whether any quota adjustment log exists in the range; absent before the server's release. */
  adjustment_logs_found?: boolean
  /** Every manual adjustment in the range, listed or not; adjustments_truncated when the list above is cut to the newest 500. Absent before the server's release. */
  adjustments_total?: number
  adjustments_truncated?: boolean
  /** Customers' consumption that was not gifted credit over the range, quota dollars, and that over range_days. Absent before the server's release. */
  paid_use_usd?: number
  range_days?: number
  paid_use_per_day_usd?: number
  /** Paid plans' quota left now, quota dollars; with paid_use_per_day_usd and the paid balances, the runway. Absent before the server's release. */
  paid_plan_quota_left_usd?: number
  commission_usd: number
  redemption_usd: number
  engine_cost: EngineDailyCost
  /** Both sides over the days the engine reported. */
  matched_official_usd: number
  matched_claude_usd: number
  /** Official-price cost of one dollar new-api charged for Claude. */
  official_per_usd: number
  plans: EnginePlanValue[]
  plans_error?: string
  /** Every pool account by plan; absent before the server's release. */
  plan_accounts?: EnginePlanCount[]
  /** new-api's charge by model, root included, largest first. */
  vendor_models?: VendorModel[]
  /** Revenue earned by vendor, root and staff left out; absent before the server's release. */
  vendor_revenue?: {
    vendor: string
    customer_usd: number
    share: number
    recognized_revenue: number
  }[]
  start_time?: number
  end_time?: number
  /** Where the days the engine reported begin within the range. */
  matched_since?: number
  /** Yuan per US dollar; new-api's charges are in yuan (useChargeFormat). */
  usd_exchange_rate?: number
  bonus_usd: number
  topup_credit_usd: number
  /** Ranges of 3 days or less; absent before the server's release. */
  hourly?: FinanceHour[] | null
  /** When the plan_accounts pool snapshot was taken, unix ms; 0 without an engine report. No pool history exists. Absent before the server's release. */
  plan_accounts_observed_at_ms?: number
  /** What each plan's accounts served at official prices over the range; absent before the engine's release and on an engine without the usage endpoint. */
  plan_usage?: EnginePlanUsage
  /** Why plan_usage could not be read; absent when it was read. */
  plan_usage_error?: string
  /** Credit check-ins awarded in the range, quota dollars (exact). Absent before the server's release. */
  checkin_credit_usd?: number
  /** Sign-up and invitee bonuses logged in the range, counts. Absent before the server's release. */
  signup_bonuses?: number
  invitee_bonuses?: number
  /** Those counts times today's QuotaForNewUser / QuotaForInvitee, quota dollars: estimates. Absent before the server's release. */
  signup_credit_estimate_usd?: number
  invitee_credit_estimate_usd?: number
  /** Absent before the server's release. */
  plan_liability?: PlanLiability | null
  plan_book?: PlanBookRow[] | null
  order_methods?: OrderMethodFunnel[] | null
  vendor_upstream?: VendorUpstreamCost[] | null
  /** Cost on billed channels with no customer revenue in the range: bills in upstream quota dollars, fees in real US dollars. Absent before the server's release. */
  upstream_unattributed_bill_usd?: number
  upstream_unattributed_fee_usd?: number
  /** The promotion channels' fees over the range, in real US dollars: the channels tab's figure before the site's rate. Absent before the server's release. */
  channel_fee_usd?: number
  /** The recorded egress IP costs over the range, the dollar and yuan entries apart; ip_costs is the stored list. Absent before the server's release. */
  ip_cost_usd?: number
  ip_cost_cny?: number
  ip_costs?: IPCost[] | null
  /** The accounts whose commission is not a cost, and what they earned in the range (part of commission_usd). Absent before the server's release. */
  commission_exempt?: UserRef[] | null
  commission_exempt_usd?: number
  /** What the processors kept of the range's paid orders, by method. Absent before the server's release. */
  payment_fees?: PaymentFee[] | null
  /** The rates payment_fees was priced at: the stored ones, or the measured defaults. */
  payment_fee_rates?: PaymentFeeRate[] | null
  groups?: GroupConsumption[] | null
  /** Each group's revenue and cost share, with the staff and unattributed rows. Absent before the server's release. */
  group_allocations?: GroupAllocation[] | null
  /** The same shares by model, with each model's charge and requests. Absent before the server's release. */
  model_allocations?: ModelAllocation[] | null
}

/** A sign-up of the range that consumed and never paid (no successful top-up with money > 0 off the wallet, ever). Quota dollars. */
export type UnpaidSpender = UserRef & {
  /** Consumption in the range. */
  consumption_usd: number
  /** The part given plans covered. */
  gift_plan_usd: number
  /** The rest of consumption, by source: credit an administrator granted by hand, redemption codes used, and the sign-up and invite gifts left. Absent before the server's release; with gift_plan_usd they sum to consumption_usd. */
  granted_usd?: number
  redeemed_usd?: number
  signup_gift_usd?: number
  /** Check-in rewards used: wallet credit that is no gift of an inviter's. Absent before the server's release, where it is inside signup_gift_usd. */
  checkin_usd?: number
  signup_method: string
  /** user_id 0 without an inviter. */
  inviter: UserRef
  created_at: number
}

/** A shared address; shared_exit says whether it is an exit (listed in shared_exit_top). */
export type SharedIP = {
  ip: string
  /** Requests from consume and error logs only; sign-ins, sessions and orders add 0. */
  requests: number
  /** Members who bought a one-per-user plan (order or balance) within 30 days of the range's end; older servers counted any plan ever bought. */
  subscription_buyers: number
  /** Members created in the range; absent before the server's release. */
  new_members?: number
  /** A shared exit at min(end, now), by the purchase check's rule: 20+ requesters in 7 days or 5+ members in 30 days who bought no one-per-user plan. Absent before the server's release. */
  shared_exit?: boolean
  users: (UserRef & {
    requests: number
    /** A real top-up (money > 0 and amount > 0); a plan order's mirror row no longer counts. */
    paid: boolean
    subscription: boolean
    /** Counts in subscription_buyers; absent before the server's release. */
    limited_plan?: boolean
    created_at: number
    balance_usd: number
  })[]
}

export type RiskInsights = StaleHours & {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  /** Sign-ups in the range, root and staff left out, soft-deleted accounts included (older servers: deleted left out, root counted). */
  signups: number
  signup_series: CountPoint[]
  series_unit: 'hour' | 'day'
  peak_signups: CountPoint
  signup_methods: NamedCount[]
  email_domains:
    | { domain: string; count: number; whitelisted: boolean }[]
    | null
  /** Sign-ups whose canonical inbox (lower case, no +tag, Gmail dots dropped) another account of any time also has. Older servers counted the address pattern instead (now alias_pattern_emails). */
  alias_emails: number
  /** Email sign-ups off the allowlist; 0 while the restriction is off or the list empty. */
  off_whitelist: number
  /** Sign-ups with no successful request. */
  zero_use_accounts: number
  /** Review addresses only (not exits), ranked before the cut to 50: then subscription_buyers, new_members, members, requests, ip. */
  shared_ips: SharedIP[]
  /** All time and now, not the range. */
  debtors: BalanceUser[]
  /** Sign-ups created at least 6 hours before the range's end; absent before the server's release. */
  signups_mature?: number
  /** Those of signups_mature with no request; absent before the server's release. */
  zero_use_mature?: number
  /** Fields below are absent before the server's release. Sign-ups in the range deleted since. */
  deleted_signups?: number
  /** Sign-ups whose address has a +tag or a dotted Gmail local part (the old alias_emails). */
  alias_pattern_emails?: number
  /** Groups of 2+ accounts sharing a canonical inbox, one at least signed up in the range; by size, then canonical; at most 20. */
  alias_clusters?: { canonical: string; users: UserRef[] }[] | null
  /** The EmailDomainRestrictionEnabled setting now. */
  email_restriction?: boolean
  /** Shared addresses before the cut to 50, and how many of them are shared exits. */
  shared_ip_total?: number
  shared_exits?: number
  /** zero_use_accounts with one or more error logs in the range; _mature: of signups_mature. */
  zero_use_failed?: number
  zero_use_failed_mature?: number
  /** Sign-ups that consumed in the range, from the user-hour rollup. */
  signup_spenders?: number
  /** Of signup_spenders, those that never paid, and their consumption in quota dollars. */
  unpaid_spenders?: number
  unpaid_spend_usd?: number
  /** unpaid_spend_usd by source: hand-granted credit, redemption codes, gift plans and the sign-up and invite gifts. They sum to unpaid_spend_usd. Absent before the server's release. */
  unpaid_granted_usd?: number
  unpaid_redeemed_usd?: number
  unpaid_gift_plan_usd?: number
  unpaid_signup_gift_usd?: number
  /** The check-in rewards in unpaid_spend_usd; with the four parts above it sums to unpaid_spend_usd. */
  unpaid_checkin_usd?: number
  /** Unpaid spenders whose hand-granted part is over half their consumption. */
  unpaid_hand_funded?: number
  /** The largest 10 by consumption. */
  unpaid_spender_top?: UnpaidSpender[] | null
  /** The shared exits, ranked as the clusters are, at most 20; shared_exits counts all of them. Absent before the server's release; read this for exits, not shared_ips. */
  shared_exit_top?: SharedIP[] | null
  /** Top 10 inviters of unpaid spenders, by gift_usd: the gift plan and sign-up gift parts of their invitees' consumption (quota dollars). Absent before the server's release, where the list is by accounts then consumption. */
  unpaid_inviters?:
    | (UserRef & {
        accounts: number
        /** Invitees with gift credit (a gift plan or sign-up gift), of accounts; absent on servers before gift_accounts, where accounts stands in. */
        gift_accounts?: number | null
        consumption_usd: number
        gift_usd?: number
      })[]
    | null
  /** Invite sign-up gift rows created in the range by status (gifted, ip_used, cap_reached, email_blocked, email_signup...), count desc. */
  signup_gifts?: NamedCount[] | null
  /** Top 10 inviters by blocked (ip_used, cap_reached, email_blocked; email_signup is not a block), then gifted. */
  gift_block_inviters?: (UserRef & { blocked: number; gifted: number })[] | null
  /** Requests the risk gate blocked in the range (customers only, observe-mode hits left out), and the same by stage over the hours or days of signup_series. Absent before the server's release. */
  gate_blocked?: number
  gate_block_series?:
    | { at: number; stages: Record<string, number> | null }[]
    | null
  /** Violation incidents of the range (a strike or a warning started one), and the same over the hours or days of signup_series. */
  violations?: number
  violation_series?: CountPoint[] | null
}

export type FunnelRow = {
  segment: string
  registered: number
  activated: number
  paid: number
  repeat: number
}

export type PaymentTiming = {
  payers: number
  /** The median time from sign-up to first payment, in hours. */
  median_hours: number
  /** Shares of payers, 0..1: paid within a day, and within a week. */
  within_day: number
  within_week: number
  same_day: number
  days_1_3: number
  days_4_7: number
  later: number
}

/** Accounts that paid before the range's end: active used quota in the range's last 14 days, lapsed used it in the 14 days before and none since. */
export type PayerActivity = {
  payers: number
  active: number
  lapsed: number
  top: (UserRef & { quota_usd: number })[] | null
}

/** One acquisition channel: the utm source, a promotion channel's invite code, the referrer host, referral, direct or unknown. */
export type AcquisitionRow = {
  channel: string
  registered: number
  paid: number
  paid_amount: number
  consumption_usd: number
}

export type GrowthInsights = {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  funnel: FunnelRow
  by_source: FunnelRow[] | null
  /** First-touch channels of the range's sign-ups; absent before the server's release. */
  acquisition?: AcquisitionRow[] | null
  by_invite: FunnelRow[]
  daily: { day: number; registered: number; activated: number; paid: number }[]
  subscription_buyers: number
  subscription_to_topup: number
  /** Ranges of 3 days or less; absent before the server's release. */
  hourly?: GrowthHour[] | null
  /** The cohort's payers' time from sign-up to first payment; absent before the server's release. */
  first_payment?: PaymentTiming | null
  /** Accounts that paid before the range's end, by recent use; absent before the server's release. */
  payer_activity?: PayerActivity | null
  /** Money paid on each day of the range; absent before the server's release. */
  topups?: GrowthTopupDay[] | null
}

/** Money paid on one day, in the payment currency; plan_money is the part spent on plans. */
export type GrowthTopupDay = {
  day: number
  money: number
  plan_money: number
  payers: number
}

/** Buckets in order, from the most recent to the longest silent; never is an account with no request. */
export type SilentBucketName =
  | 'within_1d'
  | 'days_1_3'
  | 'days_4_7'
  | 'days_8_14'
  | 'days_15_30'
  | 'days_31_60'
  | 'over_60'
  | 'never'

export type SilentPayers = {
  payers: number
  buckets: { name: SilentBucketName; count: number }[]
}

/** An egress IP or proxy host: amount in currency every cycle_months of 30 days from start until end, or until now when end is 0. Unix seconds. */
/** What one payment method's processor keeps of an order: percent of its money plus fixed yuan. */
export type PaymentFeeRate = {
  method: string
  percent: number
  fixed: number
}

/**
 * What one payment method's processor kept of the range's orders. orders and
 * money count those still paid; refunded counts those refunded since, whose
 * fee is kept too. priced is false for a method with no rate, counted free.
 */
export type PaymentFee = {
  method: string
  orders: number
  money: number
  refunded: number
  fee: number
  priced: boolean
}

export type IPCost = {
  name: string
  amount: number
  currency: 'CNY' | 'USD'
  cycle_months: 1 | 3 | 6 | 12
  start: number
  end: number
  note: string
}

/** A fee paid to a promotion channel: monthly_usd every 30 days from start until end, or until now when end is 0. Unix seconds. */
export type ChannelCost = {
  user_id: number
  monthly_usd: number
  start: number
  end: number
  note: string
}

/**
 * One acquisition source over the range. The funnel follows accounts created
 * in the range; the money covers every account the source ever brought.
 * Revenue is in yuan; the *_usd figures are quota dollars, which customers
 * buy at ¥1 each, except fee_usd, which is real US dollars.
 */
export type ChannelRow = {
  segment: 'channel' | 'invited' | 'organic'
  channel: UserRef
  tier: string
  accounts: number
  registered: number
  activated: number
  paid: number
  repeat: number
  revenue: number
  payers: number
  new_payers: number
  consumption_usd: number
  /** The unpaid wallet share taken per hour, from credits received before that hour's end. */
  gift_consumption_usd: number
  /** Credits only: given plans created in the range plus administrators' balance increases; never negative. */
  granted_usd: number
  /** Given credit not yet spent, now, on enabled accounts. */
  gift_outstanding_usd: number
  /** Commission paid by the row's accounts (source_user_id), whoever earned it, both levels. */
  commission_usd: number
  /** Fee entries no longer add up where they overlap: an entry ends where the next starts. */
  fee_usd: number
  /** The part of revenue paid by accounts created in the range; absent before the server's release. */
  revenue_new_accounts?: number
  /** Fields below are absent before the server's release. The part of revenue paid in the range by accounts created on or after fee_start, yuan; 0 without a fee. */
  revenue_since_fee?: number
  /** The earliest start among the channel's fee entries, unix seconds; 0 without one. */
  fee_start?: number
  /** GiftQuota of the row's accounts holding an affiliate gift plan and no admin plan: a lower bound on what invite gift plans covered. */
  invite_gift_usd?: number
  /** Administrators' balance decreases in the range, positive. */
  clawed_back_usd?: number
  /** Unspent given plans and unpaid wallet share, now, on disabled (not deleted) accounts. */
  gift_dormant_usd?: number
  /** Channel rows only: all commission the channel's own account earned in the range, both levels. */
  commission_earned_usd?: number
  /** The part of commission_earned_usd earned while a fee entry was active. Above 0, commission is still being credited to a fee channel; net does not subtract it. */
  commission_accruing?: number
  /** The channel's stored fee entries overlapped; the later replaced the earlier from its own start. */
  fee_overlap?: boolean
}

export type ChannelInsights = StaleHours & {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  channels: ChannelRow[]
  costs: ChannelCost[]
  usd_exchange_rate: number
  /** Sign-ups of every day of the range by source; absent before the server's release. */
  signups_by_day?: ChannelSignupDay[] | null
}

/** One day's sign-ups by source; channel_id is the channel's account, 0 for the invited and organic rows. */
export type ChannelSignupDay = {
  day: number
  sources: {
    segment: ChannelRow['segment']
    channel_id: number
    registered: number
  }[]
}

/** What one plan's accounts serve in a full week at official prices. */
export type EnginePlanValue = {
  plan: string
  tier: string
  accounts: number
  measured: number
  week_usd: number
  week_low_usd: number
  week_high_usd: number
}

/** What new-api charged for one model over the range. */
export type VendorModel = {
  vendor: string
  model: string
  usd: number
  requests: number
}

/** How many pool accounts hold one plan and tier, whatever their status. */
export type EnginePlanCount = {
  /** The vendor the account's group serves; absent before the server's release. */
  vendor?: string
  plan: string
  tier: string
  accounts: number
  eligible: number
}

/** Official-price usage summed over some accounts. */
export type EngineUsageTotal = {
  accounts: number
  requests: number
  failures: number
  served_usd: number
}

/** One pool plan and tier with what its accounts served over the range; accounts are those that served a request. */
export type EnginePlanUsageRow = EngineUsageTotal & {
  plan: string
  tier: string
  /** Served accounts created after the range began. */
  added_in_range: number
}

/** What the engine served at official prices, by plan; removed and unattributed usage are apart. */
export type EnginePlanUsage = {
  plans: EnginePlanUsageRow[]
  removed: EngineUsageTotal
  unattributed: EngineUsageTotal
}

/** Claude's cost at official prices, as corecode-engine recorded it. */
export type EngineDailyCost = {
  configured: boolean
  error?: string
  cost_usd: number
  requests: number
  /** Requests the engine had no price for; absent before the server's release. */
  unpriced_requests?: number
  daily: { day: number; cost_usd: number; requests: number }[]
}

/**
 * Root's rows are left out of every figure (older servers included them in
 * all but none). A user is active only on a row with a charge or tokens;
 * requests counts every row's count.
 */
export type ActivityInsights = {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  active_users: number
  /** new-api's charge: quota dollars that customers pay ¥1 each for, so yuan. */
  quota_usd: number
  /** Fields below are absent before the server's release, in quota dollars (yuan). The part of quota_usd charged for Claude models. */
  claude_quota_usd?: number
  /** Root's own charge in the range. */
  root_quota_usd?: number
  requests: number
  /** Claude's models at official prices. */
  engine_cost: EngineDailyCost
  /** Every model gpt-load serves; absent before the server's release. */
  engine_total?: EngineDailyCost
  /** Yuan per US dollar; absent before the server's release. */
  usd_exchange_rate?: number
  daily: {
    day: number
    dau: number
    wau: number
    requests: number
    quota_usd: number
    /** The day's Claude charge, quota dollars; absent before the server's release. */
    claude_quota_usd?: number
  }[]
  /** Each sign-up day, newest first. The counts and the activated and paid parts are absent before the server's release. */
  retention: {
    day: number
    size: number
    days: number[] | null
    /** Users of the cohort active on each day the cohort reports: the counts behind days. */
    active?: number[] | null
    activated?: RetentionSegment | null
    paid?: RetentionSegment | null
  }[]
  top_users: (UserRef & {
    quota_usd: number
    requests: number
    share: number
  })[]
  top1_share: number
  top3_share: number
  top10_share: number
  /** Ranges of 3 days or less; absent before the server's release. */
  hourly?: ActivityHour[] | null
  /** Sign-up weeks, newest first; absent before the server's release. */
  retention_weeks?: RetentionWeek[] | null
  /** Customers banded by range spend, for all models and for each vendor group; absent before the server's release. */
  spend_tiers?: SpendTierGroup[] | null
  /** Paying accounts by days since their last charged request; absent before the server's release. */
  silent_payers?: SilentPayers | null
}

/** The sign-ups of one Monday-based week; active[n] is how many used quota n weeks after the sign-up week (0 is the week itself). */
export type RetentionWeek = {
  week: number
  size: number
  /** The range began inside the week, or it is the current week. */
  partial: boolean
  active: number[]
  activated: RetentionSegment
  paid: RetentionSegment
}

export type SpendTierName = 'whale' | 'large' | 'mid' | 'tail'

/** Customers that spent at least floor_usd (and under the band above) in the range, and what they spent (quota dollars, yuan). */
export type SpendTier = {
  tier: SpendTierName
  floor_usd: number
  users: number
  quota_usd: number
}

export type SpendTierVendor = 'all' | 'claude' | 'gpt' | 'other'

export type SpendTierGroup = { vendor: SpendTierVendor; tiers: SpendTier[] }

/** One of the range's biggest customers; money figures are quota dollars (yuan) except topup_paid and subscription_paid, in the payment currency. */
export type CustomerProfile = UserRef & {
  remark: string
  registered_at: number
  topup_paid: number
  subscription_paid: number
  lifetime_usd: number
  balance_usd: number
  quota_usd: number
  share: number
  /** Spend per day over the last seven days, oldest first. */
  trend: number[]
  main_model: string
  main_group: string
  /** Unix seconds; 0 when never. */
  last_used_at: number
  active_days: number
}

/** A customer among the month's biggest whose use fell (dropped) or stopped for three days (idle). */
export type ChurnWarning = UserRef & {
  month_usd: number
  last7_usd: number
  previous7_usd: number
  last_request_at: number
  reasons: ('dropped' | 'idle')[]
}

export type CustomerInsights = {
  customers_spending: number
  total_usd: number
  top5_share: number
  top10_share: number
  top20_share: number
  top: CustomerProfile[]
  watched: number
  churn: ChurnWarning[]
  /** Absent on a server older than the movers block. */
  movers?: UsageMovers
}

/** Why a customer's spend moved: registered in the range (new), in the baseline (recent), back after spending nothing in the baseline (returning), or above or below their usual level. */
export type UsageMoverKind =
  | 'new'
  | 'recent'
  | 'returning'
  | 'growing'
  | 'shrinking'

/** The customers of one kind; money is in quota dollars. */
export type UsageMoverGroup = {
  kind: UsageMoverKind
  customers: number
  current_usd: number
  baseline_usd: number
  delta_usd: number
}

/** A customer whose spend grew most over their usual level; paid figures are in the payment currency, the rest quota dollars. inviter_id is 0 when no one invited them. */
export type UsageMover = UserRef & {
  kind: UsageMoverKind
  remark: string
  registered_at: number
  inviter_id: number
  topup_paid: number
  subscription_paid: number
  current_usd: number
  baseline_usd: number
  delta_usd: number
  main_model: string
}

/** The range's spend against each customer's usual level: the baseline's average over the range's length, the baseline being the longer of the range and seven days before it. */
export type UsageMovers = {
  baseline_start: number
  baseline_days: number
  current_usd: number
  baseline_usd: number
  delta_usd: number
  groups: UsageMoverGroup[]
  risers: UsageMover[]
}

/** One model of an API key over the range; quota_usd is in quota dollars (yuan), as the activity view's. */
export type KeyModelUsage = {
  model: string
  requests: number
  quota_usd: number
}

/**
 * One API key over the range. token_id 0 is the requests sent without a key;
 * token_id -1 is the customers' keys an hour did not keep, summed. Failed
 * requests are those not served; client_failures is the part the customer
 * caused, and service_failure_rate is the rest over requests.
 */
/** The sign-ups of a cohort who made a request (activated) or paid, and how many were active on each day. */
export type RetentionSegment = {
  size: number
  active: number[] | null
}

/** A customer's service failures over the range; the rate is the failures over the requests. */
export type FailingUser = UserRef & {
  requests: number
  service_failures: number
  service_failure_rate: number
  /** The model that failed most for the customer; empty when none did. */
  top_model: string
  top_model_failures: number
}

export type APIKeyUsage = {
  token_id: number
  token_name: string
  owner: UserRef
  requests: number
  failed_requests: number
  client_failures: number
  service_failure_rate: number
  /** Quota dollars (yuan), as the activity view's quota_usd. */
  quota_usd: number
  /** The key's part of its side's spend: customers' or staff's. */
  share: number
  top_models: KeyModelUsage[]
}

export type KeyInsights = {
  requests: number
  failed_requests: number
  client_failures: number
  service_failure_rate: number
  quota_usd: number
  active_keys: number
  /** Some keys were folded into other_keys in an hour, so active_keys is a lower bound. */
  keys_truncated?: boolean
  keys: APIKeyUsage[]
  other_keys?: APIKeyUsage
  staff_requests: number
  staff_quota_usd: number
  staff_keys: APIKeyUsage[]
  /** Customers with the most service failures, most first, at most 20; absent before the server's release. */
  failing_users?: FailingUser[] | null
  /** Hours still stored under an older version; their keys are not in the figures. */
  stale_hours: number
}

export type VendorQuality = {
  vendor: string
  models: string[] | null
  requests: number
  errors: number
  error_rate: number
  ttft_p50_ms: number
  ttft_p95_ms: number
  /**
   * Input tokens read from the cache and all input tokens, whatever the model
   * filter selects, and their ratio: the hit rate of every model the vendor
   * sells. Absent from an older server.
   */
  cache_read?: number
  cache_input?: number
  cache_share?: number
}

export type QualityInsights = StaleHours & {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  requests: number
  errors: number
  error_rate: number
  ttft_p50_ms: number
  ttft_p95_ms: number
  cache_share: number
  /** Customers only; the staff's requests and failed requests on the selected models are staff_requests and staff_errors. Absent before the server's release. */
  staff_requests?: number
  staff_errors?: number
  /**
   * The models of `models` no enabled channel serves now: taken off sale, so
   * their failures are history. Absent before the server's release.
   */
  retired_models?: string[] | null
  /** Every model in the range, whatever the filter selects. */
  models:
    | {
        model: string
        vendor: string
        requests: number
        errors: number
        error_rate: number
        ttft_p50_ms: number
        ttft_p95_ms: number
        latency_p50_s: number
        latency_p95_s: number
        cache_share: number
      }[]
    | null
  /** Each vendor's figures over every model, whatever the filter selects. */
  vendors?: VendorQuality[] | null
  /** Every model's figures, whatever the filter selects. */
  all_models?: VendorQuality
  daily: {
    day: number
    read: number
    write: number
    uncached: number
    read_share: number
    ttft_p50_ms: number
    error_rate: number
    requests: number
    errors: number
  }[]
  stream_ends: NamedCount[]
  status_codes: NamedCount[]
  error_reasons: NamedCount[]
  /** Failed tries whose reason is not in error_reasons, which keeps the most frequent; absent before the server's release. */
  error_reasons_other?: number
  /** Customers' failed tries over every model: the sums of status_codes and error_reasons. Absent before the server's release, and withheld, with vendor_failures, while stale_hours is above zero. */
  failed_tries?: number | null
  /** Each vendor's failed tries by reason and by status code, largest vendor first; absent before the server's release. */
  vendor_failures?: VendorFailure[] | null
  truncated: boolean
  /** Ranges of 3 days or less, following the model filter as daily does; absent before the server's release. */
  hourly?: QualityHour[] | null
  /** Each vendor's first-response time by day and, for a range with hourly rows, by hour; absent before the server's release. */
  ttft_vendors?: TTFTSeries[] | null
  /** Each vendor's requests and failed requests by day and, for a range with hourly rows, by hour, over the selected models; a day or hour with no request has no point. Absent before the server's release. */
  vendor_trends?: VendorTrend[] | null
  /** Customers only, as the capacity view's categories (ErrorCategory names, no_channel included); absent before the server's release. */
  error_categories?: NamedCount[] | null
  /** On every successful response from the server's release; absent before it. */
  tasks?: TaskOutcomes | null
  refusals?: QualityRefusals | null
}

/**
 * One vendor's failed tries. reasons and status_codes hold its top ten; the
 * other_ fields count the rest, so each list and its rest add up to
 * failed_tries.
 */
export type VendorFailure = {
  vendor: string
  failed_tries: number
  reasons: NamedCount[] | null
  other_reasons: number
  status_codes: NamedCount[] | null
  other_status_codes: number
}

/** revenue counts orders by when they were paid, as FinanceInsights.revenue. */
export type BusinessInsights = StaleHours & {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  inviters: number
  invitees: number
  invitee_spend_usd: number
  invitee_payments: number
  commission_usd: number
  commission_to_spend: number
  top_inviters: (UserRef & {
    invitees: number
    active_invitees: number
    spend_usd: number
    payments: number
    commission_usd: number
  })[]
  models:
    | {
        model: string
        quota_usd: number
        share: number
        requests: number
        users: number
        per_request_usd: number
        revenue_estimate: number
        cache_share: number
      }[]
    | null
  revenue: number
  groups: NamedCount[]
  clients: NamedCount[]
  clients_truncated: boolean
}

export type InsightsRange = { start_time: number; end_time: number }

/** The spans the funds view's user table reads, in hours. */
export type UserSpendHours = 1 | 5 | 12 | 24 | 168

/**
 * One customer's use over the window: new-api's charge (quota dollars, paid
 * ¥1 each) and gpt-load's official-price cost (US$) shared out to them, with
 * their balance and everything they have ever paid, in yuan.
 */
export type UserSpendRow = UserRef & {
  email: string
  requests: number
  quota_usd: number
  engine_usd: number
  topup_paid: number
  subscription_paid: number
  balance_usd: number
}

export type UserSpend = {
  hours: UserSpendHours
  start_time: number
  end_time: number
  usd_exchange_rate: number
  engine_configured: boolean
  engine_error?: string
  customers: number
  quota_usd: number
  root_quota_usd: number
  engine_usd: number
  customer_engine_usd: number
  root_engine_usd: number
  unattributed_engine_usd: number
  users: UserSpendRow[]
}

/**
 * Where a channel's cost comes from: the upstream's bill, its spend counter,
 * a monthly fee, or nowhere.
 */
export type UpstreamCostSource = 'upstream' | 'fee' | 'none'

/**
 * How a channel's cost is measured: the upstream's own bill, the requests'
 * sample, or its cumulative spend counter, whose rise over the range is the
 * cost. Absent before the server's release.
 */
export type UpstreamCostGranularity = 'day' | 'request' | 'meter'

/**
 * One channel over the range. requests and errors count attempts, root's
 * included. failure_rate = (errors - client_errors) / (requests + errors) on
 * servers that send client_errors, errors / attempts before. An auto-disabled
 * channel (status 3) is listed without traffic, and a channel with tasks in
 * the range whatever its status.
 */
export type UpstreamChannel = {
  id: number
  name: string
  status: number
  /** Fields to tasks are absent before the server's release. Why and when the channel was disabled, or on an enabled multi-key channel its latest still-disabled key; unix seconds. Absent when unknown. */
  status_reason?: string
  status_time?: number
  /** Keys the channel holds (1 for a single-key channel) and how many are disabled. */
  key_count?: number
  disabled_keys?: number
  priority: number
  host: string
  requests: number
  /** Served requests without root's and staff's. */
  customer_requests?: number
  errors: number
  /** Failed attempts the client caused: 4xx but 401, 402, 403, 404 and 408 (429 never). */
  client_errors?: number
  failure_rate: number
  rescued: number
  /** The part of cost_usd no model row takes, in the upstream's quota dollars. */
  unmatched_cost_usd?: number
  /** Tasks submitted on the channel in the range; absent with none. */
  tasks?: TaskOutcome | null
  revenue_usd: number
  cost_usd: number
  cost_source: UpstreamCostSource
  /** Absent before the server's release. */
  cost_granularity?: UpstreamCostGranularity
  /**
   * Where a counter's cost begins: the first reading the range has of a
   * counter read nowhere before it, so the days before carry revenue with no
   * cost. Absent when the cost covers the whole range.
   */
  cost_since?: number
  monthly_fee_usd: number
  latest_cost_at: number
  /**
   * The newest charged request of the channel in the range after
   * latest_cost_at; 0 when none followed.
   */
  latest_revenue_at: number
  upstream_group: string
  upstream_group_ratio: number
  ttft_p50_ms: number
  ttft_p95_ms: number
  latency_p50_s: number
  prompt_tokens: number
  cache_read_tokens: number
  /**
   * Input tokens over the range's current hours, replayed log by log: each
   * log's uncached prompt by its own billing rule plus its cache reads and
   * writes. Absent before the server's release.
   */
  cache_input_tokens?: number
  /** Cache-read tokens over the same hours as cache_input_tokens. */
  cache_hit_tokens?: number
  completion_tokens: number
  reasons: NamedCount[]
  /** The balance last read from the upstream, in dollars paid (the upstream's dollars times credit_price); absent before the server's release. */
  balance?: number
  /** When it was read, unix seconds; 0 when no balance has ever been read, whatever balance says. Absent before the server's release. */
  balance_updated_at?: number
  /** Dollars paid per dollar of the upstream's balance, below 1 where a top-up granted a bonus; absent before the server's release. */
  credit_price?: number
}

/** cost_usd includes bills under the name the channel's model mapping sent upstream, split by served requests when several names map to one. */
export type UpstreamModel = {
  model: string
  channel_id: number
  requests: number
  /** Absent before the server's release, as on UpstreamChannel. */
  customer_requests?: number
  errors: number
  client_errors?: number
  failure_rate: number
  rescued: number
  ttft_p50_ms: number
  latency_p50_s: number
  revenue_usd: number
  cost_usd: number
}

/** A row can exist for tasks alone. */
export type UpstreamDay = UpstreamTaskCounts & {
  day: number
  channel_id: number
  requests: number
  errors: number
  /** As on UpstreamHour; absent before the server's release. */
  client_errors?: number
  revenue_usd: number
  cost_usd: number
}

export type UpstreamRescue = { from: number; to: number; count: number }

export type UpstreamInsights = StaleHours & {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  channels: UpstreamChannel[]
  models: UpstreamModel[]
  daily: UpstreamDay[]
  rescues: UpstreamRescue[]
  truncated: boolean
  /** Ranges of 3 days or less; absent before the server's release. */
  hourly?: UpstreamHour[] | null
  /**
   * Each billing group's input-weighted cache rate by channel, customers
   * only, over the range's current hours; absent before the server's release.
   */
  cache_groups?: UpstreamCacheGroup[] | null
}

/** One billing group's served requests on one channel. */
export type UpstreamCacheChannel = {
  channel_id: number
  requests: number
  input_tokens: number
  cache_read_tokens: number
  cache_write_tokens: number
  /** cache_read_tokens over input_tokens; 0 without input. */
  cache_rate: number
}

/** One billing group's totals, its channels busiest first by input. */
export type UpstreamCacheGroup = Omit<UpstreamCacheChannel, 'channel_id'> & {
  group: string
  channels: UpstreamCacheChannel[]
}

/** A metric of a model's day the model-behavior view judges. */
export type BehaviorMetric =
  | 'output'
  | 'reasoning'
  | 'ttft'
  | 'latency'
  | 'errors'

/**
 * A metric that moved past 40% (yellow) or 60% (red) against the same input
 * band's seven earlier days. Band 0 is the error rate, which has none.
 */
export type BehaviorFlag = {
  metric: BehaviorMetric
  level: 'yellow' | 'red'
  band: number
  value: number
  baseline: number
  /** Value over baseline, less one. */
  change: number
  samples: number
}

export type BehaviorDay = {
  day: number
  requests: number
  output_p50: number
  /** Over the requests that recorded reasoning tokens; 0 when none did. */
  reasoning_p50: number
  /** The part of the day's requests that recorded reasoning tokens. */
  reasoning_share: number
  ttft_p50_ms: number
  latency_p50_s: number
  /** Failed tries the upstream answers for. */
  tries: number
  error_rate: number
  statuses: NamedCount[]
  cache_share: number
  flags: BehaviorFlag[]
}

export type BehaviorModel = {
  model: string
  vendor: string
  requests: number
  daily: BehaviorDay[]
}

export type ModelBehavior = {
  logs_since?: number | null
  models: BehaviorModel[]
  /** The last day's flags, red first. */
  alerts: (BehaviorFlag & { model: string })[]
  /** Upper bounds, in input tokens, of input bands 1 to 3; band 4 is above. */
  band_limits: number[]
  /** Final hours of the range not stored yet; the figures cover the rest. */
  missing_hours: number
}

/** The kinds of money a customer spent for nothing. */
export type WasteKind = 'refusal' | 'failed_billed' | 'gate_wallet'

/**
 * One day (or hour) of the experience view in quota dollars: wasted money by
 * kind; beside it what customers cancelled, the task refunds, and the one-hour
 * cache's premium and saving; and reports by category.
 */
export type ExperiencePoint = {
  at: number
  refusal_usd: number
  failed_usd: number
  gate_usd: number
  cancel_usd: number
  cache_paid_usd: number
  cache_saved_usd: number
  refund_usd: number
  refusals: number
  bug: number
  suggestion: number
  billing: number
  other_feedback: number
}

/** A kind's total: requests, customers and money. */
export type ExperienceKind = {
  kind: string
  requests: number
  users: number
  usd: number
}

export type ExperienceRefusal = UserRef & {
  at: number
  model_name: string
  category: string
  usd: number
  request_id: string
}

export type ExperienceGroup = {
  name: string
  requests: number
  users: number
  usd: number
}

/** A customer's wasted money by kind, with whether they filed a report and have gone silent. */
export type ExperienceUser = UserRef & {
  refusal_usd: number
  failed_usd: number
  gate_usd: number
  total_usd: number
  requests: number
  filed_feedback: boolean
  /** Last request hour within thirty days; 0 when none. */
  last_request_at: number
  silent: boolean
}

/**
 * The one-hour cache's trade: what its writes cost over five-minute ones
 * (paid), the part on writes nothing of the key requested within the hour
 * (unread), and what its reads saved over the writes a five-minute entry would
 * have needed after a pause (saved). net is saved less paid.
 */
export type ExperienceCache = {
  paid_usd: number
  writes: number
  unread_usd: number
  unread_writes: number
  saved_usd: number
  reads: number
  net_usd: number
  users: number
  /** Requests whose log lacks what pricing them needs. */
  unpriced: number
}

export type ExperienceWaste = {
  /** Where the logs read for the kinds begin: later than the range's start when the range is longer than the view reads. */
  log_start: number
  /** The same for the one-hour cache. */
  cache_start: number
  /** The last write the unread estimate could judge; the hour after it is still open. */
  cache_judged_until: number
  /** What customers consumed over [log_start, end): the whole the shares are of. */
  consumed_usd: number
  total_usd: number
  /** A log scan reached its row bound. */
  truncated: boolean
  /** Hours stored under an older version, served until stored again: they lack cancels, causes and the cache's trade. */
  stale_hours: number
  kinds: ExperienceKind[]
  /** The failed kind by what broke: reset, http2, eof, timeout, panic, ping_fail, other, unknown. */
  failed_causes: ExperienceGroup[]
  /** Failed requests that returned no output token, and their money. */
  failed_no_output: number
  failed_no_output_usd: number
  /** Charged requests the customer hung up on: not waste of ours. */
  cancelled: ExperienceKind
  cancelled_no_output: number
  cache: ExperienceCache
  refusals: ExperienceRefusal[]
  refusal_models: ExperienceGroup[]
  refusal_reasons: ExperienceGroup[]
  refunds: ExperienceKind
  refund_models: ExperienceGroup[]
  top: ExperienceUser[]
  silent: ExperienceUser[]
  /** Of the checked wasteful customers, how many filed a report. */
  reported_top: number
  checked_top: number
}

export type ExperienceWaiting = UserRef & {
  id: number
  category: string
  title: string
  created_time: number
}

export type ExperienceLapsed = UserRef & {
  category: string
  at: number
  before_usd: number
}

export type ExperienceFeedback = {
  total: number
  statuses: NamedCount[]
  categories: NamedCount[]
  replied: number
  /** Seconds from a report to the first administrator change to it. */
  first_reply_p50: number
  first_reply_p90: number
  open: number
  unanswered_24h: number
  rewarded: number
  reward_usd: number
  senders: number
  judged: number
  active: number
  pending: number
  before_usd: number
  after_usd: number
  waiting: ExperienceWaiting[]
  lapsed: ExperienceLapsed[]
}

export type ExperienceInsights = {
  /** Where the logs begin, unix seconds; see LogsSince. */
  logs_since?: number | null
  series_unit: 'day' | 'hour'
  series: ExperiencePoint[]
  waste: ExperienceWaste
  feedback: ExperienceFeedback
}

/**
 * One way of winning customers over the range (GET /api/site-insights/campaigns).
 * Quota figures (cost_usd to lapsed_usd) are quota dollars, which customers buy at
 * ¥1 each, so they read as yuan next to paid_money and pack_money, which are in the
 * payment currency. cost_usd is what the campaign cost: the quota given, except a
 * newcomer plan (sold, so the quota its buyers used) and a paid channel (its fee
 * over the range). given_usd is handed out, used_usd spent, lying_usd still
 * spendable and lapsed_usd a plan that ended unspent. Recipients received in the
 * range and payers paid afterwards, up to now: paid_money is what they paid, and
 * pack_money the newcomer plan's own price.
 */
export type CampaignRow = {
  kind: string
  cost_usd: number
  given_usd: number
  used_usd: number
  lying_usd: number
  lapsed_usd: number
  recipients: number
  payers: number
  paid_money: number
  pack_money: number
}

/** The newcomer plan's buyers in the range: bought it, used it up, paid again. */
export type NewcomerFunnel = {
  bought: number
  used_up: number
  repaid: number
  repaid_after_used_up: number
  pack_money: number
  repaid_money: number
  given_usd: number
  used_usd: number
  price_money: number
}

export type CampaignInsights = {
  rows: CampaignRow[]
  /** The promotion rows together, an account once; compensation is left out. */
  total: CampaignRow
  newcomer?: NewcomerFunnel
}

/** One day of the newcomer-plan address gate (GET /api/site-insights/gate). */
export type GateDay = {
  day: number
  wallet: number
  other_plan: number
  refused: number
  /** Quota dollars the wallet paid for the wallet rows. */
  wallet_usd: number
  users: number
  exits: number
}

export type GateExit = { kind: string; requests: number; users: number }

/** Accounts an administrator marked as one studio's, as of now. */
export type GateCrowd = {
  accounts: number
  gated: number
  granted_usd: number
  used_usd: number
  unused_usd: number
}

/** Accounts exempted by hand, the gate's known mistakes. */
export type GateExemptions = {
  accounts: number
  in_range: number
  gated: number
  wallet_before_usd: number
  refunded_usd: number
}

export type GateInsights = {
  days: GateDay[]
  exits: GateExit[]
  wallet: number
  other_plan: number
  refused: number
  wallet_usd: number
  users: number
  crowd: GateCrowd
  exemptions: GateExemptions
}

/**
 * One upstream account, its channels pooled by host: the freshest balance read
 * on any of them, and what its bill spent over the last `days` days (7). basis
 * says how the bill is read: "request" per request, "day" in the supplier's day
 * totals, "none" not at all, which leaves days_left absent. daily is the spend
 * per block, oldest first; days_left is balance over the daily average and is
 * absent without spending.
 */
export type UpstreamAccount = {
  host: string
  channels: number[]
  names: string[]
  balance: number
  balance_updated_at: number
  balance_channel: number
  basis: 'request' | 'day' | 'none'
  spent_usd: number
  daily_usd: number
  daily: number[]
  days_left: number | null
  /** Dollars paid per dollar of the upstream's balance; balance and spend are already multiplied by it. Absent before the server's release. */
  credit_price?: number
}

/** A channel served inside the deployment whose balance is the pool's own figure, not money: never given a runway. */
export type UpstreamPool = {
  channel: number
  name: string
  balance: number
  balance_updated_at: number
}

export type UpstreamRunway = {
  days: number
  at: number
  accounts: UpstreamAccount[]
  pools: UpstreamPool[]
}

/**
 * A customer with a persona block in the admin remark. Spend is quota dollars
 * over the 30 days that end at the page's end: a dollar is ¥1 to the customer.
 */
export type PersonaCustomer = {
  user_id: number
  username: string
  display_name: string
  /** One of the block's sectors, or `unidentified`. */
  sector: string
  detail: string
  tags: string[]
  /** The human note before the block. */
  remark: string
  spend_usd: number
  /** Unix seconds of the last hour with a request; 0 when there was none. */
  last_active: number
  /** The MM-DD the block was written. */
  persona_date: string
}

/** One sector's customers, and their share of the persona customers' spend. */
export type PersonaSector = {
  sector: string
  customers: number
  spend_usd: number
  share: number
}

/** A customer at or above the whale floor who has no persona block. */
export type PersonaWhale = {
  user_id: number
  username: string
  spend_usd: number
  last_active: number
}

/** The personas view. */
export type PersonaInsights = {
  window_days: number
  total_spend_usd: number
  sectors: PersonaSector[]
  customers: PersonaCustomer[]
  whale_floor_usd: number
  whales: PersonaWhale[]
}
