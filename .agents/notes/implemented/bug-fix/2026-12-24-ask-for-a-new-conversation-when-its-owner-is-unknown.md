# Agent Note: Ask for a new conversation when its owner is unknown

Status: implemented

## Problem

In a group with a [session-exclusive channel](../feature/2026-12-24-isolate-sessions-by-channel.md),
a conversation that carries signed history and has no binding is refused. The refusal was a 503
with the text `session_binding_unavailable`. Claude Code resends a 503, so one conversation sent
the same body ten times in three minutes, and its user saw a service failure with nothing to act
on. The refusal was in the server's output only, not in the `logs` table.

A conversation loses its binding in ordinary use: the binding is scoped to the key's group, so
changing the group leaves it behind, and it expires after an idle hour by default.

## Decision

These answers apply when no ordinary channel can take the conversation. Otherwise it
[moves to one](../feature/2026-12-24-move-exclusive-sessions-off-a-failed-channel.md).

- That refusal is a 400 with the code `new_conversation_required`. The message, in the client's
  language, asks for a new conversation, names `/clear`, and says what causes it.
- It writes one error log on channel 0 with the same code. The site insights count it as a client
  error.
- The other binding failures keep the 503: Redis did not answer, or the owning channel is disabled.
  Those can recover, and the conversation should wait for its owner.
- A request with signed history and no session identifier also keeps the 503. A new conversation
  would be refused again on its second turn, so the advice would be wrong.

## Alternatives considered

- **Answer 409.** It describes the state, but Anthropic's SDK resends a 409.
- **Log it as `no_channel`.** The group does serve the model, and `corecode-infra`'s relay-watch
  pages a group outage on those rows.
- **Send the conversation to an ordinary channel.** Left out of this change, which only words the
  refusal. The linked decision adopted it later.

## Consequences

A refused user has to start over or, after a group change, change the group back.

## Verification

`TestDistributeExplainsModelsTheRequestCannotReach` sends one conversation through the distributor
in the group that served it and in a group with an exclusive channel, and reads the answer and the
log. The Responses WebSocket path records the same log and has no test of its own.
