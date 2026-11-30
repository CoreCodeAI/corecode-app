# Agent Note: Read the shortest site-insights range as today

Status: implemented

## Problem

The `/site-insights` range presets were 1, 7, 30, 90 and 365 days back from now. The 1-day preset, labelled "24 hours", ran from the top of the hour 24 hours ago, so at 23:09 it covered yesterday 23:00 to now and compared it with the 24 hours before. An operator reading the funds tab wanted today's revenue against yesterday's at the same time of day, which no preset gave.

## Decision

The 1-day preset (`TODAY_DAYS` in `web/src/features/site-insights/lib.ts`) reads today on every tab and is labelled "Today". `days=1` in the URL keeps its meaning as the shortest preset.

- `rangeStart(now, TODAY_DAYS)` is the viewer's local midnight, from the browser's offset at `now`, floored to the hour as every range is. The other presets are unchanged.
- `previousRange` compares today with yesterday from midnight to the same time: `[start - 1 day, now - 1 day)`. A range of days still ends its previous period where it starts. Both are `rangeSpan` back, so `alignPrevious` lines each hour up with the same hour yesterday without change. `previousWindow` in `growth-analysis.ts` reads its bounds from `previousRange`.
- `rangeHours` counts the hours from the range's start through the one now is in, instead of `days * 24 + 1`. For a range of days the count is the same.
- The server is unchanged: it takes the bounds the console sends and already splits days at the viewer's midnight by `tz_offset`.

## Alternatives considered

**Changing only the funds tab.** Every tab shares one `days` search parameter, so "1 day" would have meant today on one tab and the last 24 hours on the next.

**Comparing today with all of yesterday.** A part of a day against a whole one reads as a fall every morning.

## Consequences

- Just after midnight, today holds an hour or less, and every tab reads near-empty figures against yesterday's same few minutes.
- A page left open past midnight keeps the earlier day until Refresh moves its end, as it keeps every range's end.
- A viewer whose offset is not whole hours starts at the hour their midnight falls in.

## Verification

`web/src/features/site-insights/__tests__/range-and-logs.test.ts` covers today's start at UTC, UTC+8 and UTC-5, its hours, and its previous period. The console's typecheck and the site-insights tests pass.
