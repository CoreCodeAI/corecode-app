# Agent Note: Return a fallback session to the top priority tier

Status: implemented

## Problem

A group can hold a primary channel and a fallback at a lower priority, meant to serve only when the
primary fails. Session affinity defeated that. A session pin (one hour, renewed by every request)
and a token's last channel (ten minutes, renewed likewise) were honored whatever the channel's
priority. With `switch_on_success`, one failover moved both to the fallback, and the token's later
sessions inherited it through the last-channel fallback, so a busy token stayed on the fallback for
as long as it kept calling. Sessions created while two channels briefly shared a priority stayed on
the one that later became the fallback. Upstream new-api has the same behavior and tests for it
(`TestChannelAffinityRetryPriorities`, "affinity hit").

## Decision

`channel_affinity_setting.prefer_top_priority`, true by default in this fork: on a first attempt, a
remembered channel (rule pin or last channel) is used only while it is in the highest priority tier
among the group's enabled channels for the model that pass the request's filters
(`model.IsChannelInTopPriority`). Otherwise the binding is treated as unusable, as for a disabled
channel: it is cleared (unless `keep_on_channel_disabled`), the request takes the normal priority
selection, and the channel that serves it is recorded. The decision log records `below_top_priority`.

- A `strict` session keeps its channel: strict asks for the original channel, and refusing it would
  turn a priority change into an error.
- In an auto group, the first group that holds the channel decides; a lower tier there is not
  rescued by a later group.
- Retries are unchanged: a failed top-tier attempt still falls through to the lower tiers.
- Without the memory cache the check reports true and the binding is kept as before. Production
  runs with Redis, which turns the memory cache on.

The upstream test keeps the upstream semantics by leaving the option false; the new cases set it.

## Alternatives considered

**Change the behavior unconditionally.** It rewrites an upstream contract and its test, and every
upstream sync would conflict there.

**Clear the affinity cache after changing priorities.** It fixes the sessions present at that
moment, and the next failover sticks again.

## Consequences

A session on a lower tier moves to the top tier on its next request and rewrites its prompt cache
once there. While the top tier fails, each request tries it first and fails over, as a request
without a binding already did. Groups whose channels share one priority, and models no affinity
rule covers, are unaffected. The option has no console control; set it through the option API.

## Verification

`go test ./service/... ./model/... ./controller/... ./middleware/... ./relay/... ./setting/... -count=1`
passes. `TestChannelAffinityRetryPriorities` adds four cached cases: a lower-tier binding goes to the
top tier first, a top-tier binding is kept, a strict session keeps a lower binding, and an auto group
skips a lower binding. With the gate forced open, the first and the last fail.
