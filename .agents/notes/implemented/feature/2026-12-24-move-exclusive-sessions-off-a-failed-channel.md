# Agent Note: Move an exclusive session off a channel that fails

Status: implemented

## Problem

A [session-exclusive channel](2026-12-24-isolate-sessions-by-channel.md) kept its sessions when it
failed or was disabled, so those sessions failed until it came back. A session whose owner was
unknown was refused, even when the group had channels that would have served it.

The exclusivity exists because some upstreams refuse a turn they did not write. The refusal works
in one direction: such an upstream rejects sessions that move in, and ordinary channels accept
sessions that move out.

## Decision

- A healthy owner keeps its sessions. A recovered higher priority does not move them.
- When the owner fails a request or is disabled, the request goes to ordinary channels. If one
  answers, the session belongs to that channel and does not return.
- An enabled owner that does not serve the requested model keeps the session. That one request
  goes elsewhere.
- With no ordinary channel to take the request, the owner is retried, as before.
- A session with an assistant turn and no known owner goes to ordinary channels.
  [The request for a new conversation](../bug-fix/2026-12-24-ask-for-a-new-conversation-when-its-owner-is-unknown.md)
  remains for a group that has none.
- An upstream that refuses a foreign turn is recognized by its error text. The request moves to
  another channel, whether or not the refusing one is exclusive. If every channel refuses, the
  client is asked for a new conversation.

The new owner replaces the old one by compare-and-set. A slow request cannot undo a move that a
later request made.

## Alternatives considered

- **Return to the owner when it recovers.** It would refuse the turns written elsewhere.
- **Move to another exclusive channel.** It would refuse the session for the same reason.
- **Keep the session and ask the user to start over.** The user loses the conversation although
  another channel can continue it.

## Consequences

One failure is enough to move a session, and the new channel starts without its prompt cache. A
short upstream outage therefore moves every session active during it, and exclusive channels
regain traffic only from new conversations.

The refusal is matched by its wording. If the upstream rewords it, the client sees a plain 400
again.

## Verification

The routing tests run each rule on the memory and the Redis store. `TestRelay*` tests send whole
conversations through the distributor and the relay against stub upstreams that fail or refuse.
They cannot show that a real upstream accepts a signed turn from another one.
