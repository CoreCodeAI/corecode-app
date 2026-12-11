# Agent Note: Make the channel cache tab readable at a glance

Status: implemented

## Problem

The tab from #506 renders the upstream tab's cache panel unchanged. That panel
is built to sit at the end of a tab of many panels, and read on its own it
fails:

- Six columns of digit-grouped counts. The largest group reads
  `13,512,089,017` input tokens, so a row is four ten-digit numbers whose
  differences are not visible; the rate the tab exists to show is the last and
  smallest thing in the row.
- Every group is drawn twice: a section heading with the group's name, then an
  "All channels" row carrying the same group's figures.
- Ten rows a page over four pages, so no two groups are compared on screen.
- The rate is plain text with no length to compare, and the column beside it
  was labelled "billed as cache read" in Chinese.

## Decision

`ChannelCacheTab` is now its own table rather than `UpstreamCacheGroups`:

- **The group row carries the group's figures.** The heading row from the
  previous render and the "All channels" row are one row: the group's name
  (bold), its channel count or the name of its only channel, and the group's
  requests, tokens and rate. A group with one channel gets no channel row.
- **Tokens are compact.** Input, reads and writes read `49.6亿` / `4.3B` from
  `numCompact`, with the exact figure in the cell's title. Requests stay exact;
  they are small enough to read to the digit.
- **The rate is a bar and a share.** `Meter` draws the rate beside the percent,
  so a column can be compared by length before it is read. The group's rate is
  semibold, its channels' plain.
- **No paging.** The whole view is 12 groups and 25 rows over the last 24
  hours, so every group is on screen at once.
- **The panel says the whole.** Its description carries the weighted rate of
  every group, the order the groups are in (by input, busiest first) and, when
  there are any, the hours left out under an older rollup.
- The upstream tab keeps `UpstreamCacheGroups`: it is one panel among many
  there, and paging keeps that tab short.

## Verification

- `bun check -b` (2,069 files), `bun run lint:check`, `bun run format:check`
  pass; the site-insights suite (68 files, 821 tests) passes.
- After the console release: screenshotted the live tab at
  `/site-insights?tab=channel-cache` and read the group totals against the
  endpoint's figures.

## Alternatives considered

- **Improve the shared panel instead.** Rejected: the panel pages its rows to
  keep the upstream tab short, and that tab does not need the composition bar;
  one component cannot be both.
- **Collapse each group to a row that expands to its channels.** Rejected: the
  per-channel rate is the reason the operator opens the tab, and 25 rows fit.
- **Colour the rate by how good it is.** Rejected: a vendor that reports little
  cache, such as Gemini, is not failing, and red would say it is.

## Rollback

Revert the commit; the tab renders `UpstreamCacheGroups` again, and no server
code changes.
