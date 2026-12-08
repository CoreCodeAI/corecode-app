# Agent Note: Size the Sub2API pool from logged cost and show its use

Status: implemented

## Problem

The account pool tab lost the engine pool's analysis when Sub2API replaced the engine.
It showed only each account's utilization percentage and availability. An operator
could not see the dollars left, how long they would last at the present pace, why an
account took no traffic, which resets were coming, which weekly quota would lapse
unused, or the pool's use by hour and day.

## Decision

The collector reads more of Sub2API's scoped admin API. Every read beyond the inventory
and usage batch is optional. A failed optional read names itself in the snapshot's
`missing` list, and the figures it feeds are absent, not zero. The collection still
succeeds.

- With `accounts.read`, each account carries its name, the reason and end of any block
  (error, disabled, unschedulable, expired, rate limited, overloaded, cooling),
  concurrency, priority and group ids. It also carries the 7-day Fable and Sonnet windows
  and the reauthorization and ban flags.
- With `accounts.stats.read`, each window carries the cost and requests Sub2API logged
  in it, and each account carries today's stats and its last 14 days.
- With `groups.list.read`, group names are read. With `groups.capacity.read`, live group
  concurrency is read too.

A window's size is the cost logged since the window's first reading divided by the
utilization added since. It is measured only once at least 3 points have been added. The
first reading and the measurement are stored on the window in the snapshot. A new window
carries the last one's size, marked `earlier`, until it measures its own. Dividing the
whole cost by the whole reading would count use outside Sub2API as ours: on 2026-12-08,
one account read 100% with no request from us. Fable draws more quota per dollar, and the
help text says so. There is no per-model weighting.

Spend per hour is the change in each account's cost for today between collections,
credited to the hour of the collection. A fall in today's cost starts a new Sub2API day.
The snapshot keeps seven days of hourly rows for each platform, holding the spend, the
five-hour dollars left and the availability counts. Each account keeps its last day of
buckets.

The tab has a Claude/OpenAI switch, a verdict line and summary figures. The verdict gives
the runway at the present pace against the next reset, blocked accounts, accounts that
need signing in and unsized accounts. The summary covers schedulable accounts and slots,
5-hour and 7-day dollars left, spend per hour and today. Below those are a sortable
account table, spend by hour, upcoming resets, weekly quota that will lapse unused, and
use by day. Account names are shown, because the page is Root-only and operators need
names to tell accounts apart. Email fields, credentials and the key stay on the server.

## Alternatives considered

Hourly demand could be read from new-api's logs for the Sub2API channel, but its units
are customer charges, not Sub2API's account cost, and it would need a conversion.
Sub2API's dashboard trend needs the global `dashboard.read` permission, which grants
site-wide business reports. A Redis list of raw samples would allow any later
aggregation, but the collector would have to read it whole every five minutes. Folding
each collection into the previous snapshot keeps the read the same size.

## Rollout

Release the app server and console. The current credential holds only `accounts.read`
and `accounts.usage.read`. The tab then names `accounts.stats.read` and `groups.list.read`
as missing and shows utilization only. Adding those permissions, and optionally
`groups.capacity.read`, to the scoped key in Sub2API takes effect at the next collection.
The first measured sizes appear once a window has added 3 points after the release.

## Consequences

Sizes are absent for idle accounts and for windows mostly used outside Sub2API. Use by
an owner during our traffic still lowers a size without being flagged. A collection gap
puts the gap's spend into the hour of the next collection. The end of an old window
after its last collection, and of a Sub2API day after its last collection, is not
counted.

## Verification

`go test ./service -run '^TestSub2API' -count=1` covers calibration from the first
reading, the 3-point floor, the size carried across a reset, block reasons, hourly spend
with a day rollover, and a credential without the optional permissions.
`bunx vitest run src/features/site-insights` covers the analysis functions and the tab.
A local collector run against production Sub2API, through the tunnel, read 5 accounts
with nothing missing.
