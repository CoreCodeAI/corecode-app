# Agent Note: Distinguish a missing weekly limit from an unknown reading

Status: implemented

## Problem

A successful usage read can report a five-hour window and no weekly window.
`jab02 中转` is such an account: its subscription has only a five-hour limit.
The pool table rendered every absent window as “Unknown”, which also means
that the provider did not report a value. An account that legitimately has no
weekly limit therefore looked like another failed read.

## Decision

Keep `Unknown` for a failed read, an absent sample, or an account whose
reading has no windows at all. In the accounts table, when the latest read
succeeded, has a timestamp, and reported a five-hour window but no weekly
window, say “No 7-day limit” in the weekly cell instead.

The decision is per account. Other accounts in the same table keep their
weekly readings, and a present weekly window still renders normally. This
does not change the Sub2API collector or synthesize a zero-utilization window:
the absence is the provider's answer.

## Alternatives considered

- Keep “Unknown” for every absent window. Rejected because it conflates an
  account with no weekly limit with an unreadable or failed sample.
- Render 0% and an empty meter. That would claim a measured value where the
  provider reported no window.
- Hide the weekly cell for that account. A fixed table column cannot drop one
  cell without changing the row's shape.

## Verification

`bun run test -- src/features/site-insights/__tests__/sub2api-quota-tab.test.tsx
src/features/site-insights/__tests__/sub2api-limits.test.tsx
src/features/site-insights/__tests__/sub2api-quota.test.ts` covers a successful
five-hour-only account beside an account with a weekly window.
`bun run typecheck`, `bun run lint:check`, and `bun run format:check` passed.
