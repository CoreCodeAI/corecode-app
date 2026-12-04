# Agent Note: Cost a channel by the rise in its spend counter

Status: implemented

## Problem

Three of the Claude groups the site sells — `aiyun` (channel 25), `zzshu` (23)
and `artai` (24) — were costed by nothing. Their sites answer no per-request
bill and no per-day bill: the only figure they return is what a key spent in
total since its account was opened. `upstreamInsightsFromHours` therefore gave
each of them an empty cost, and `/site-insights` counted their revenue at a
100% margin, which made the site's gross margin read far higher than it is.

## Decision

A third cost granularity, `UpstreamCostGranularityMeter` (`meter`), is read from
that counter, and a range's cost is the rise of the counter across it.

- `service/upstream_cost_task.go` reads `/v1/dashboard/billing/usage` on each
  channel's base URL every `upstreamMeterInterval` (15 minutes), with the
  channel's own key, and stores one `model.UpstreamMeterRead` row per reading:
  `ChannelId`, `ReadAt`, and `UsedUSD` (the counter in dollars, the answer's
  cents divided by 100). Readings are idempotent — a row already stored for the
  same channel and second is kept — because every server reads.
- `meterSpend` in `model/site_insights_upstream.go` turns the readings into
  money per `meterRise`: the last reading before the range is the baseline, and
  each later rise is charged to the day of the reading that closed it. A
  channel first seen inside the range keeps only its first reading as the
  baseline, so history older than that reading is dropped instead of landing on
  one day — unless the channel was created inside the range, which spent nothing
  before it: that channel's first reading is charged whole, so a group added
  after the range opened is costed exactly for the whole range. A counter that
  fell — a replaced account's — charges its rises only.
- A reading costs a channel only when nothing more specific priced it: a
  channel read per request or per day keeps those rows, and a billed channel
  keeps its bill. The counter names no model, so its rise is spread over the
  models the channel served by the charge each carried, and a channel that
  served no charge at all puts its rise in `unmatchedCost`.
- Retention keeps the newest reading before the cutoff, so the oldest stored
  rise still has a baseline.

## Alternatives considered

**Reading the counter per day.** The upstream answers a counter, not a bill;
asking it for an arbitrary day returns the same cumulative figure, and a
per-day figure would have to be invented from two readings anyway.

**Comparing the counter with the site's own charge.** Sub2API's own record of
what customers paid has no relation to what the upstream key spent; the
counter is the only ground truth for these three.

## Consequences

- A channel whose upstream supports neither bills nor a counter still has no
  cost, and the vendor panel now names the revenue it carries with no bill.
- The range's cost of a metered channel is as fine as the readings: a rise is
  charged to the day it closed, so the newest day reads low until the next
  reading lands.
- A channel created inside the range is costed exactly from its counter, with
  nothing withheld: AiyunRouter and 吱吱鼠 Claude, both created on 12-02 or
  later, read their whole counter against the 7-day range. A channel that
  predates the range and had no reading before it still reports `cost_since`,
  and the vendor panel names the moment and withholds the rate — forty minutes
  of cost against seven days of revenue read as a 97.3% margin before this. The
  rate returns once a reading older than the range exists, which readings every
  15 minutes make the next range's case.
- A rate limit no longer costs six hours: `upstreamRetryAfter` holds a 429 or a
  5xx for `upstreamCostRetrySoon` (2 minutes) and only a site that does not serve
  the read for the long hold. A new-api site returns its newest 1000 log entries
  and no page parameter changes that, so a channel held for hours loses those
  requests for good: 吱吱鼠 Claude's per-request bill covered 22–35% of a day
  during the hours production answered 429 and 100% in the hours it did not.
- The panel now prints the assumption a bill's dollars rely on — an upstream
  bill is in that upstream's own quota dollars, compared with revenue one for
  one — and the table says how much of the charge carries no cost.

## Verification

`model/site_insights_upstream_meter_test.go` covers the baseline, a rise inside
the range, a fall, a channel first seen inside the range, and one created inside
it. `model/site_insights_upstream_test.go` covers the last of those against the
range's rows.
`service/upstream_cost_task_test.go` covers the reader. The console's
`finance-tab.test.tsx` covers the uncosted share and the channel table's
ordering; `upstream.test.tsx` covers the reordered columns. `go test ./model/
./service/` passes apart from `TestUpstreamAddressesMaskOnlyConfiguredAddresses`,
which fails on this machine's `ALL_PROXY` and fails the same way without this
change.
