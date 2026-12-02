# Agent Note: Offer the last 24 hours beside today on site-insights

Status: implemented

## Problem

`2026-11-30-site-insights-today.md` turned the 1-day preset from the last 24 hours into today. Today answers "how does today compare with yesterday so far", but early in the day it holds a few hours, so it no longer shows whether use is rising. The operator wanted both.

## Decision

The range toggle gains "Last 24 hours" left of "Today". It is the 1-day preset read rolling: the URL carries `days=1&rolling=true`, and `days=1` alone keeps meaning today, so existing links do not change.

- `rangeStart(now, days, rolling, offset)` returns the viewer's midnight only for `TODAY_DAYS` without `rolling`; rolling starts 24 hours back at the top of that hour, as before 2026-11-30.
- `previousRange` needs no flag: for the rolling range `min(start, end - 1 day)` is `start`, so the previous period is the 24 hours before it and the two share no hour.
- `rolling` is ignored for any other `days`; choosing a day preset clears it.
- `InsightsSpanContext` hands panels each view's start instead of its day count, so partial-day marks follow the same start as the queries.

## Alternatives considered

**A new `days` value for the rolling range.** `days` is a day count every panel multiplies and compares; a sentinel would have to be special-cased in each of them.

**Giving `days=1` back to the last 24 hours.** It would silently change the meaning of links shared since 2026-11-30.

## Verification

`web/src/features/site-insights/__tests__/range-and-logs.test.ts` covers the rolling start at two offsets, its hours and its previous period.
