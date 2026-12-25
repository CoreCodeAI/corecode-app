# Agent Note: Step around a channel that keeps failing

Status: implemented

## Problem

When a supplier goes down, every request still starts on its channel, waits for the failure and only
then moves on. On 2026-12-25 channel 71 failed about 1,130 attempts between 16:09 and 16:41. Nearly
every customer was still answered by the next channel, but each request paid the wait first: 1.9
seconds on average and about 18 seconds at the 95th percentile.

Automatic disabling does not cover this. It acts on single errors that name a dead account, and a
channel it disables needs a probe or an operator to come back.

## Decision

- **An option turns it on.** `RelayAvoidFailingChannels` is a request policy option, off by default.
  The console shows it with the retry settings when the server offers it.
- **A channel is failing one model** once at least 5 attempts failed within a minute and they were at
  least 80% of the attempts that finished. Its other models are not affected.
- **Other channels then go first for a minute.** After that one request tests the channel. An answer
  ends the wait; a failure doubles it, up to 5 minutes.
- **It only reorders.** The channel stays enabled, and it serves as before when the group has nothing
  else for the request.
- **Only failures that another request would likely meet count**: channel errors, 401, 402, 403, 429
  and 5xx. Other 4xx, local errors, a client that left and requests on the caller's own upstream key
  count nothing.
- **A session leaves a failing channel** and stays on its fallback until the channel answers again. A
  session in strict mode keeps its channel, and so does a conversation that an exclusive channel owns:
  [that move](2026-12-24-move-exclusive-sessions-off-a-failed-channel.md) is for good, so only a
  failure of the conversation's own request makes it.
- **Saving a channel in the console clears its record**, so an operator's fix is tried at once.

The request's decision log names each channel passed over (`channel_failing`), and the server log has
a line when a channel is set aside and when it answers again.

[Retry every channel in a priority tier](2026-12-10-retry-every-channel-in-a-priority-tier.md)
rejected counting errors per channel and disabling after a threshold, because failover already
reached a working channel without new state. That still holds for the success rate. This change takes
on the state to save the wait before the failover, and it disables nothing.

## Alternatives considered

- **Disable the channel after a threshold.** A wrong decision would remove capacity until someone
  notices, and a group with one channel would stop.
- **Lower the channel's priority.** The setting belongs to the operator, and undoing the change after
  a restart would need a stored copy.
- **Share the counts through Redis.** One server handles the traffic outside a release, and it learns
  a failing channel within seconds.

## Consequences

- A replay of 485,506 production attempts from the 7 days to 2026-12-25 gives 276 waits. They avoid
  14,515 of 50,469 failed attempts (29%) and move 2,291 successful ones (0.5%) to another channel,
  where a session starts with a cold prompt cache. The replay cannot tell whether the other channel
  would have answered.
- Requiring 3 failures avoids 30% and moves 0.6%; requiring 10 avoids 25% and moves 0.4%. Waits up to
  10 minutes instead of 5 avoid 30%. None is clearly better than the chosen values.
- Channel 21 met the rule 80 times and avoids nothing, because its groups have no other channel for
  those models. Only a second supplier helps there.
- The record is process memory. A restart clears it, and during a release both servers learn on their
  own.
- Task submissions and the Responses WebSocket follow the order but do not add to the counts.

## Rollout

Nothing changes on release. After turning it on, watch the "is failing" lines by channel, the share
of failed attempts, and the cache hit rate of the sessions that moved.

## Verification

- `controller/relay_failing_channel_test.go` runs the distributor and the relay against two
  upstreams: requests and sessions leave a failing channel, a lone failing channel still serves,
  request errors do not count, an exclusive conversation keeps its owner, the channel stays enabled,
  and nothing changes with the option off.
- `TestChannelHealthSetsAFailingChannelAside` covers the thresholds, the test request, the doubled
  wait and answers that began before the failure.
- `TestRequestPolicyDatabaseMatrix` covers persistence and rejected values; `routing.test.tsx` covers
  the console switch with and without server support.
