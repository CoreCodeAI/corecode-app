# Agent Note: Replay cache rates by group and channel from the logs

Status: implemented

## Problem

The upstream tab's "Cache hit" column was guessed. `channelTokens` in
`web/src/features/site-insights/upstream.ts` divided a channel's summed cache
reads by its summed prompt tokens, and chose whether those prompt tokens
include the cache by whether every model the channel served starts with
`claude`. Logged prompt tokens include cache reads in OpenAI-style usage and
leave them out in Anthropic-style usage, and one channel can carry both: Claude
sold through an OpenAI-style relay, or Claude and GPT on one relay. Billing
already records the rule on each log (`other.prompt_includes_cache`, read by
`uncachedPrompt`), but the channel hour kept only summed prompt tokens, so the
rule was lost before the view could apply it. Cache writes were also left out
of the input, unlike the quality tab's cache rate by vendor.

There was no figure per billing group, the unit the site sells.

## Decision

- **Replay each log's input.** `logInputTokens` is a served log's uncached
  prompt by its own billing rule (`uncachedPrompt`), plus its cache reads and
  writes. Async task logs are left out.
- **Per channel:** `InsightChannelHour` gains `InputTokens`, the sum of
  `logInputTokens` over the hour, staff included like the channel's other
  figures. The view returns `cache_input_tokens` and `cache_hit_tokens` per
  channel over the range's current hours, and the console's "Cache hit" column
  reads them; the old guess remains only as a fallback for a server or range
  without them.
- **Per group:** `insightGroupUse` in the hour summary gains `Cache`, keyed by
  channel: requests, input, cache reads and writes, customers only, like the
  group's quota. It lives in the summary JSON, so no new table.
  `UpstreamInsights.CacheGroups` sums it over the range: each group's
  input-weighted rate (sum of cache reads over sum of input) and the same per
  channel, busiest first.
- **Rollup version 7 → 8.** A version-7 hour has neither figure. A stale hour is
  left out of both the replayed channel figures and the group figures, rather
  than read as zero cache; `stale_hours` already tells the page.
- **Console:** a "Weighted cache rate by group" panel under the channel table
  (`components/upstream-cache-groups.tsx`), one section per group, with a
  channel row per channel when the group used more than one.

## Alternatives considered

- **Scan the logs on each request.** Exact, but a 30-day range re-reads every
  consume log; the hour rollup already reads each log once and the view loads
  hours.
- **Store the uncached prompt only and add the cache in the view.** The same
  numbers with one more step in each reader; the input is the figure both
  readers need.
- **Keep the guess and add Claude-in-OpenAI-format cases.** Still a guess per
  channel; the per-log rule already exists.

## Consequences

- After the release every stored hour is version 7, so the group panel and the
  replayed channel rate are empty until hours are rebuilt from the logs, and
  `stale_hours` counts them. Hours older than the logs kept stay version 7 and
  never get these figures.
- The group rate covers customers; the channel rate also counts staff's
  requests. A channel's rate and the rate of its only group can differ by
  staff traffic.
- Cache writes are input, so a group that writes much and reads little reads
  low, matching the quality tab.

## Verification

- `go test ./model -run 'TestUpstreamCacheGroupsReplayEachLog|TestUpstreamInsightsDatabaseMatrix|TestSiteInsightsDatabaseMatrix|TestInsightHourSpansHours'`
  passed on SQLite, MySQL 8.0 and PostgreSQL 15. The new test puts an
  Anthropic-style log, an OpenAI-style Claude log and a GPT log recorded
  without cache on two channels and two groups, a staff log, and a stored
  version-7 hour; it pins the relay at 700/1400 where summed prompt tokens read
  700/1200, staff out of the groups, and the stale hour out of both figures.
- Mutation: with `logInputTokens` returning raw prompt plus cache writes, the
  new test failed (rates of 108% and 400%); restored, it passed.
- With SQLite, `go test ./model ./controller ./router` passed.
- Console: `format:check`, `lint:check`, `typecheck`, `build` and
  `vitest run src/features/site-insights` (72 files, 839 tests) passed.
  `first-load:check`: `/sign-in` 1087, `/dashboard/overview` 941 and `/keys`
  1087 bytes under budget. `i18n:sync` reports no missing or extra keys.
- Not checked in a browser.
