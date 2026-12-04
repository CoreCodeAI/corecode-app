# Agent Note: Remove the overview cache-miss banner

Status: implemented

## Problem

The customer overview opened with an alert when recent long-context requests missed the cache, for example "2 次长上下文请求没命中缓存，共扣费 $8". It counted the last 100 consume logs, linked `/docs/cache/` and a filtered usage-log view, and could be dismissed for 24 hours. On 2026-12-04 the owner asked for that banner to be removed. A miss is still a real charge; the alert only announced it.

## Decision

- `OverviewAlerts` keeps the low-balance and empty-balance alerts. It no longer renders the cache-miss alert, and it no longer reads `recent` or `overview:cache-banner-dismissed-at`.
- `summarizeRecentLogs` no longer counts costly misses, their quota, non-stream misses, or the oldest request. Those fields existed for the banner's title, copy, and log link. Cache hit rate and first-token time stay, and the request list still marks a miss on its own row.
- Delete the five locale keys only the banner named, from all eight locale files: the title, both "Among the last" explanations, `How to avoid`, and `View these {{count}}`. `Learn more` stays: the per-request cache tooltip names it. `Dismiss` stays too, and moves from the `core` locale part to `rest`, because the overview no longer names it. The plan-gate banner loads `rest` before it renders its own dismiss control.
- The usage-log `cacheMiss` filter and the per-request cache tooltip stay. The banner was their only entry from the overview.

## Alternatives considered

- Hide the banner with the existing 24-hour dismissal. The owner asked for the banner to be gone, and a dismissal returns it the next day.
- Leave the five keys. A key no console source names is filed in the `core` locale part, which `/dashboard/overview` and `/keys` load on first visit.
- Stop marking misses on individual request rows. Those rows are how a customer reads one charge; the request was only to remove the overview alert.

## Consequences

- The overview no longer opens with a cache-miss alert, including after a long request that missed the cache. The balance alert still shows when the balance is low or empty.
- A customer can still open a miss from the request list and its tooltip. Nothing on the overview links to the `cacheMiss` filter.
- The five strings and their translations leave the console.
- This is a console release. Billing and the server are unchanged.

## Verification

- `bun run typecheck`: a planted `const x: number = 'a'` failed with TS2322, then the real run reported no type errors in 2,075 files across 2 projects.
- `bun run lint:check`: no new lint findings. `bunx oxlint -c .oxlintrc.json` on the five changed dashboard files listed those five files and reported nothing.
- `bun run test`: 452 files, 4,741 tests passed. The overview suite includes a long cache-miss request and expects no alert.
- `bun run format:check`: finished on 2,114 files.
- `localeParts` on this branch and on `origin/main` at `250da9c6d`: the five keys were `core` on main and absent here. `Dismiss` moved `core` → `rest`. No key moved into `core`.
- `bun run build && bun run first-load:check`, compared with a build of `250da9c6d` (the console is unchanged on `765f66ed0`): locally, `/sign-in` 1,077 bytes left (main 1,010), `/dashboard/overview` 1,275 (main 127), `/keys` 1,421 (main 838). CSS `index.css` is byte-identical. The branch `dist/` does not contain the banner text; main's core locale chunks did. Main's CI for `250da9c6d` left 86 bytes on `/dashboard/overview`; this change adds about 1,148 bytes of room there.
- `node ../corecode-infra/scripts/verify-agent-notes.mjs --component .agents/notes` reports the same 64 pre-existing findings on `250da9c6d` and on this branch. The new note adds none.
- Not verified in a signed-in browser. The overview test renders the page.
