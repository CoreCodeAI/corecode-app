# Agent Note: Read next week's demand from the last week, not the latest hours

Status: implemented

## Problem

The owner reported on 2026-11-30 that the pool tab's smart forecast showed a large gap in
the coming week on Fridays, and none by Sunday. Use is lower at weekends, so the forecast
swung with the day it was made on.

The cause was two readings that both follow the weekday:

- **The level** came from the latest hours (`demandLevel`, 12-hour half-life), so a Friday
  forecast started at the week's busiest days and a Sunday one at its quietest.
- **The growth** was a line fitted to the last seven days. A Saturday-to-Friday window
  starts with the weekend and ends on the peak, so it read as growth. A Monday-to-Sunday
  window ends on the weekend, so it read as decline. On 2026-11-27 it read +6.2% a day and
  on 11-29 +3.1%.

At noon Beijing time the next week's forecast read 102.7k on Friday 11-27, 107.7k on
Saturday and 71.7k on Sunday 11-29, in `quota_data` units of 1/500,000 dollar. The week to
11-29 had used about 76k.

## Decision

- **The level is the last week's** (`demandWeekLevel`): use over the shape's multiples
  across the last 168 hours. A whole week holds every weekday once. `demandProfile.recent`
  is now this level over the last 24 hours' mean, so `burn_usd_per_hour`, the weekly load
  and every addition count read a week's demand.
- **The latest hours drift out of it.** `demandProfile.drift` is the latest hours' level
  over the week's. It multiplies the forecast at once and halves every 12 hours
  (`driftAt`), so the next hours still start where use is. The runway's projection, `over`
  and the smart model apply it. The outlook sends it as `drift` beside `momentum`.
- **Growth is week over week** (`demandGrowth`): the last week's use against the week
  before's, as a daily rate under the same bound and damping. Where in the week the series
  ends no longer moves it.
- **History is 28 days**, so every past forecast the band is scored on has two weeks
  behind it for its growth. The band is rescored on the new forecast.
- **The smart forecast's help text says so**, in every locale.

## Evidence

`TestDemandBacktest` (`service/engine_demand_backtest_test.go`) replays the outlook's smart
model over hourly Claude `quota_data` exported with `scripts/relay-sql.sh` and prints the
mean absolute log error by horizon, and the mean error by the Beijing weekday the forecast
was made on. The same file ran on main and on this change. Data ran from 10-22 to 11-30
02:00 UTC.

Origins from 11-10, after the growth of early November had stopped:

| | 24 h | 72 h | 168 h | 168 h spread by weekday |
|---|---|---|---|---|
| Before | 0.182 | 0.170 | 0.174 | 0.44 (Mon +0.19, Sat −0.25) |
| After | 0.169 | 0.142 | 0.152 | 0.07 |

Origins from 11-05, which include the turn from growth to flat:

| | 24 h | 72 h | 168 h | 168 h spread by weekday |
|---|---|---|---|---|
| Before | 0.196 | 0.188 | 0.201 | 0.27 |
| After | 0.191 | 0.202 | 0.251 | 0.19 |

The next week's forecast at noon read 76.9k on Friday 11-27, 83.2k on Saturday and 79.7k on
Sunday.

Against the other models on origins from 11-10, smart was still the closest at 5, 24, 72
and 168 hours. On origins from 11-05 it tied the 24-hour line at 72 and 168 hours: 0.202
against 0.203, and 0.251 against 0.248.

`TestDemandForecastHoldsAcrossTheWeek` builds four weeks of weekdays at 1.2 and weekends at
0.6. On main it read growth of +12.4% a day from a Friday and −12.4% from a Sunday, and next
week's demand at 276 and 79 against a true 173. After the change both are within 6%.

## Costs

A week's level is half a week behind steady growth. Under 8% a day, past forecasts fell
about a quarter short over three days. The band's top scale carries that, so the High
scenario still covers it. Across the growth of early November the week-ahead error rose
from 0.201 to 0.251, as the table shows.

## Alternatives considered

- **Weekday multiples** for each Beijing weekday, read over the mean of the week around
  each day. They did not improve any horizon. Weekends ran above weekdays during the
  October growth and below them in November, so four weeks of history learned the wrong
  sign: Saturday read 1.15 when it was now about average.
- **Carrying the week's level forward by its growth**, `exp(growth × c)` for c of 1, 1.75,
  2.73 and 3.5 days. This helped across the growth turn (168 h 0.262 at c = 1.75) but hurt
  the steady weeks (0.194 to 0.353). Week-over-week growth lags the turn, so the correction
  overshoots once growth stops.
- **Keeping the seven-day fit with the week's level.** Steady-week error at 168 hours was
  0.111, but the fit's weekday swing returned. The forecast read 85.2k on Friday 11-27 and
  80.4k on Sunday, with a weekday spread of 0.20.
- **A 24-hour drift half-life.** It was within 0.003 of 12 hours at 168 hours, and 12 hours
  matches the level's own half-life.

## Verification

- `go test ./...` and `go vet ./service`. `TestDemandForecastHoldsAcrossTheWeek` and the
  week-over-week growth fail on main when the test alone is copied there.
- Console: `bun run typecheck`, `lint:check`, `oxlint` on the changed files, `bun run test`
  (444 files), `build` and `first-load:check`. The reworded key stays in the `rest` part.
  `/keys` has 12 bytes of room against main's 116 locally. The entry is byte-identical to
  main's apart from eight chunk hashes, so the 104 bytes are brotli on the new hashes.
