# Agent Note: Show in-flight sessions over the concurrency limit in the pool table

Status: implemented

## Problem

The pool tab's accounts table showed only the concurrency limit (the column called
「可用并发」). An operator could not tell whether an account was busy without
opening Sub2API's account list, which shows the current count over the limit.

## Decision

- Copy `current_concurrency` from Sub2API's account inventory into the quota
  snapshot (`sub2APIQuotaAccount.current_concurrency`). The inventory is read
  with the existing five-minute snapshot collection, so the numerator has the
  same freshness as the other account readings.
- In the accounts table's concurrency cell, render `current/limit`, for example
  `2/3`. When the live limits response is loaded, the denominator is its
  `effective_concurrency` (the limit in force after platform defaults);
  otherwise the snapshot's `concurrency` is the fallback. A missing
  `current_concurrency` keeps the previous limit-only display for old
  snapshots, and a limit of 0 is shown as `∞`.
- Rename the column from `Slots` to `Concurrency (current / limit)`; the old
  name described the limit alone. Keep the scheduling priority beneath it and
  keep the concurrency cell's click-to-edit limit dialog.

## Alternatives considered

- Group-level concurrency used/max is live but cannot be attributed to one
  account row.
- Calling the Sub2API inventory on every browser refresh would duplicate the
  quota collector and its credential; the five-minute snapshot already carries
  the account's concurrent-session count.

## Verification

`go test ./service -run '^TestSub2API' -count=1` covers copying
`current_concurrency` into the snapshot, alongside the existing collector
checks. `bun run test -- src/features/site-insights/__tests__/sub2api-limits.test.tsx
src/features/site-insights/__tests__/sub2api-quota-tab.test.tsx
src/features/site-insights/__tests__/sub2api-quota.test.ts` covers `2/3` and
`1/6 · Own` cell output. Frontend typecheck, lint baseline and format check
passed.
