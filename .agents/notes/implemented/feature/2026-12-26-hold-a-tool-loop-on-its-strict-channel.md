# Agent Note: Hold a tool loop on its strict channel

Status: implemented

## Problem

Channel 79 signs thinking that channels 41 and 67 refuse. While a tool loop runs, the client must
replay the loop's thinking, and the relay's resend without thinking (#496) deliberately leaves the
turn in progress alone. When channel 79 fails in the middle of a loop, failover turns a 504, which
Claude Code retries, into a 400 that every retry repeats.

[Session exclusivity](2026-12-24-isolate-sessions-by-channel.md) covers the opposite case, an
upstream that refuses sessions moving in, and moves a session out when its channel fails.

## Decision

A channel setting, `session_strict`, holds a request on the channel its session or token used
before when either is true:

- the turn in progress replays a thinking block;
- the session is pinned and the request has no assistant turn, such as a title. Served elsewhere,
  it would move the pin under the running loop.

A held request is not retried on another channel, not moved by priority or by a failing channel,
and not given the 60-second first-byte limit. After a 5xx its pin stays, so the client's own
retry returns to the channel.

A new prompt is not held. The relay drops the history's thinking when another channel refuses it,
so a session can leave a channel that is down.

## Alternatives considered

- **Set the Claude affinity rule to `strict`.** The rule has no group or channel condition, so it
  would stop retries for every Claude group. It also clears the pin after a 5xx, and the client's
  retry may land on another channel.
- **Hold every request of the session.** An outage would keep the session failing until an
  operator disabled the channel.
- **Drop the thinking of the turn in progress.** The API requires it while a loop continues.

## Consequences

A loop on a channel that stays down fails until the user sends a message. Disabling the channel
releases its sessions, and a loop running at that moment gets the 400. So does a loop whose tool
runs longer than the pin's one hour.

Two first requests of one session can still open on different channels; the last to finish owns
the pin.

## Verification

`TestRelayHoldsAToolLoopOnItsStrictChannel` and its siblings send conversations through the
distributor and the relay against stub upstreams. They cannot show which signatures a real
