# Agent Note: Read the Sub2API pool's demand and weekly windows correctly

Status: implemented

## Problem

On 2026-12-11 the pool tab's 供需预估 read 「近 24 小时没有 Claude 消耗记录」, $0 demand and
0 accounts to add, while the pool spent about $156 an hour and two of five accounts sat at
100% of their 5-hour windows. Two faults:

- **Demand read $0.** `sub2APIDemandLevel` keyed hours by `time.Time`. The snapshot's hours
  come back from JSON in UTC; the outlook reads them at `time.Now()`, in the server's zone.
  Go compares a `time.Time` map key's location too, so no hour matched. The test used one
  zone for both and passed.
- **Supply ignored the weekly windows.** The outlook assumed Sub2API accounts have no 7-day
  limit (true of the OAuth accounts on 12-08). The aarrp tunnel accounts collected since #500
  report 7-day windows measured at $800–1,200 each, so the week binds: about $5,100 a week
  across five accounts, $30 an hour. The outlook counted 33.6 five-hour windows a week each,
  $20,800, and the 7-day supply four times too high.

## Decision

- Key the demand hours by unix seconds.
- Rate demand over the collector's unbroken hours. The collector skipped 12-10 22:00 to
  12-11 15:00 CST (no apikey account was collected before #500), and counting the gap as
  idle cut the day's rate to a fifth. With fewer than 24 unbroken whole hours, the open hour
  and the unbroken hours behind it give the rate; linear_12h falls back to that rate until
  12 hours are read. With none, the daily fallbacks stay.
- An account that reports a sized 7-day window is bounded by it: week left and its reset
  come from the window, `week_limited` is true, and an added account brings the median
  week. Accounts without one keep the stand-in week that never binds. The console already
  draws the week-limited views from the engine era; no frontend change.

## Verification

- `TestSub2APIDemandLevelReadsUTCHoursFromALocalClock` reads $0 on the base and $10 an hour
  here.
- `TestSub2APIDemandLevelRatesOnlyTheUnbrokenHoursAfterAGap` and
  `TestSub2APIPoolOutlookIsBoundByAReportedSevenDayWindow` cover the gap and the week.
- Run on the production snapshot of 12-11 16:49 CST: demand $158/h (last hour $199),
  sustainable $30/h, week capacity $5,106, 7-day reach $9,143 ($4,357 held plus $4,786 of
  weekly resets), first short in 1.4 hours, about 20 median accounts to cover the week.
