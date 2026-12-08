# Agent Note: Run the Sub2API pool forward and drop the weekly column

Status: implemented

## Problem

#481 removed the account pool tab's supply-and-demand outlook along with the engine. The
outlook showed what the pool can spend over the next 5 hours, 24 hours and 7 days,
whether that covers each demand forecast, and how many accounts to add. Its projection
code stayed in `service/engine_outlook.go`, but it reads the retired engine, so the
overview's pool signals have also been empty since then. The 7-day column and cards were
always empty: the Sub2API accounts have no weekly limit. Operators also asked for each
account's used dollars and for the estimate of the window that Sub2API's console shows.

## Decision

When `Sub2APIQuotaKey` is set, `readPoolOutlook` builds the outlook from the collector's
Redis snapshot instead of the engine (`service/sub2api_outlook.go`), and marks it
`source: "sub2api"`. The projection, the demand models and the additions search are the
engine's own, through a new shared `projectPool`.

- **Window size.** An account's size is the measured one (#484), else Sub2API's console
  estimate (the window's cost × 100 ÷ its utilization), else the median size, counted in
  `assumed`. Errored, disabled, unschedulable, expired, banned and signed-out accounts add
  nothing. A rate-limited, overloaded or cooling account counts from the time it returns.
- **No weekly window.** These accounts get a stand-in week larger than their 5-hour windows
  can serve over the horizon, so it never binds, and the outlook reports
  `week_limited: false`. The week capacity is reported as 5-hour capacity × 168/5, so the
  sustainable supply and the load are measured against the 5-hour windows. An added
  account is the pool's median one (`plan: "sub2api"`).
- **Demand level.** The level is the Claude accounts' logged cost over the last 24 hours,
  from the snapshot's hourly rows. Until the collector has run a day, it falls back to the
  latest whole Sub2API day (Beijing time), then to today's cost so far. The 1-hour and
  12-hour linear models need the full day of rows. The shape and trend of demand still come
  from new-api's hourly Claude use.

The tab restores the "quota left" and "supply and demand" panels for Claude. Without a
weekly window it hides weekly resets, weekly load and the weekly-left curve. It shows
nothing from an outlook the engine built. Each account's 5-hour cell reads used % · used $,
then dollars left of the window's size, with its source: measured, last window, or Sub2API
estimate. The 7-day column, the 7-day card and the lapsing-quota panel appear only when an
account reports a weekly window.

## Alternatives considered

The tab could have shown only Sub2API's estimate. The first production windows measured
$83–$112 per 5 hours where the estimate read about $38, because use outside Sub2API counts
in the utilization but not in the cost. So the estimate is the fallback, and the tab names
it. A separate weekless projection would duplicate about 300 lines of the engine's
simulation. A stand-in week that cannot bind leaves that code unchanged.

## Rollout

The change ships with the app server and console; it needs no new permission. The overview
and capacity tabs read the same outlook, so their pool signals return with it.

## Consequences

Until the collector has run for a day, the demand level is a whole-day average and the two
short linear models are unavailable. A pool with both weekly and weekless accounts would
report `week_limited: false` and hide the weekly figures; no such pool exists. The weekless
stand-in makes the weekly-left series meaningless, and the console does not draw it.

## Verification

`go test ./service -run 'Sub2API|Outlook' -count=1` covers sizing order, exclusions, cooling
returns, the median stand-in, 5-hour-only supply, additions and the demand fallbacks.
`bunx vitest run src/features/site-insights` covers the weekless panels, the hidden weekly
column, used dollars, and the source check. I ran the outlook locally against production's
snapshot of 2026-12-08 18:21 CST, with flat demand. It counted 5 accounts, 1 of them
assumed. The 5-hour capacity was $467 and the sustainable supply $93/h. Demand was $4.5/h,
a load of 4.8%, and the result was enough with 0 accounts to add. First load is 35 bytes
smaller than main.
