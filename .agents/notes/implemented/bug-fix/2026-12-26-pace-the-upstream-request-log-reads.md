# Agent Note: Pace the upstream request log reads

Status: implemented

## Problem

The upstream cost task read every channel's request log on every five-minute tick. A
new-api site limits token queries per client address, 20 in 20 minutes by default, over all
keys and shared by `/api/log/token` and `/api/usage/token/`. 吱吱鼠 serves ten of our
enabled channels, so two ticks used the allowance and the next two were refused. On
2026-12-26 the log showed that cycle for hours.

corecode-infra's `relay-watch.py` reads the same account's balance through the same
allowance. Its reads failed too, and a balance used for the days-left alert was up to
half an hour old.

## Decision

A channel's request log is read every 15 minutes while the channel spends, and every hour
while it does not. Spending is a change in the channel's own `used_quota` since the last
read, so no query is added, and a standby channel that takes over is read on the next
tick. A refused read is not a read and is tried again on the next tick, as before.

A Sub2API site has no request log and keeps its own 15-minute bill interval.

## Alternatives considered

- **Read through other addresses.** It would evade the site's limit instead of respecting it.
- **A budget per site.** It needs an order among channels and a site's limit, which the
  site does not publish. The two intervals keep ten channels under it.
- **Thirty minutes while spending.** A new-api site returns a key's newest 1,000 entries.
  In the 14 days to 2026-12-26 one channel had 853 in 15 minutes and 1,448 in 30.

## Consequences

- Ten channels all spending make about 13 reads in 20 minutes, which leaves room for the
  balance reads. With most of them on standby it is about half that.
- A request's upstream cost shows up to 20 minutes late, under the console's 30-minute
  stale threshold.
- During a release both servers read, so the allowance can run out for one window.

## Verification

`go test ./service -run 'RequestLog|RefusedLog|Sub2API|NewAPIBill|Meter|RateLimited'` runs the
ticks against a stub site: a busy, an idle and a standby channel, a refused read, and a
Sub2API site. The peaks come from production `upstream_costs`.
