# Agent Note: Give the cache rates their own tab

Status: implemented

## Problem

The operator reads each channel's token-weighted cache rate from SQL by hand:
cache reads over input, per channel and per billing group, over a day or a
range. The upstream view already carries those figures as a panel
(`cache_groups`, `upstream-cache-groups.tsx`), but reaching them means opening
a tab full of per-channel money, errors and latency, and reading one panel in
the middle. The operator asked for the figures as a tab of their own.

## Decision

- **A view of its own, computed from the same code.** `GetChannelCacheInsights`
  loads the hours (`loadInsightHours`) and returns
  `upstreamCacheGroups(hours)` unchanged, plus the names and types of the
  channels it mentions and the count of stale hours. Nothing is recomputed, so
  the tab and the upstream panel cannot disagree. It is served at
  `GET /api/site-insights/channel-cache` (`ops:read` for access tokens), capped
  at 92 days like the other hour-reading views, and cached by `cachedRead` under
  the key `channel-cache`.
- **The tab reuses the panel.** `ChannelCacheTab` renders `UpstreamCacheGroups`
  with the view's data. That panel's prop type and the two helpers behind it
  (`channelNamer`, `cacheGroupRows`) now take only the fields they read
  (`cache_groups`, `channels`), so the upstream view and the cache view both
  fit, and the panel is not duplicated.
- **Placement.** The tab sits in the operations group between service quality
  and upstreams: it reads the same hours and the same success-only logs.
- **Each locale names it.** `Channel cache` is translated in all eight locale
  files.

## What the tab shows

Each billing group's input-weighted cache rate, with its channels under it when
it used more than one: requests, input tokens, cache reads, cache writes and
the rate. A request's input is its uncached prompt, read by the rule billing
recorded on it, plus its cache reads and writes, so busy requests weigh more.
The figures cover customers only — `addCache` runs on the customer path — and
hours stored under an older rollup version are left out rather than read as no
cache (`stale_hours` counts them).

## Verification

- `bun check -b` (2,069 files) and `bun run lint:check` pass; `bun run build`
  produces the console.
- `go build`, `go vet` and `go test ./model -run Insight` (50 tests) pass.
- After the release: `GET /api/site-insights/channel-cache?days=1` returns the
  same rows the SQL gives for the day, and the tab renders them.

## Alternatives considered

- **Read the upstream view in the tab.** Rejected: it loads money, errors,
  latency and per-day series the tab never shows, and its shape is the
  upstream tab's contract.
- **A new aggregation over raw logs.** Rejected: the hourly rollups already
  carry the per-channel cache figures, and a raw read over 92 days would cost
  seconds per request.

## Rollback

Revert the commit. The console release goes out separately; a console without
the tab simply does not open it, and the endpoint is additive.
