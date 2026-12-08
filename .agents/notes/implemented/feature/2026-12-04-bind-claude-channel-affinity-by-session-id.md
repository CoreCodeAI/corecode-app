# Agent Note: Bind Claude channel affinity by session id

Status: implemented

Amended on 2026-12-08 by `../bug-fix/2026-12-08-keep-an-unkeyed-claude-request-on-its-tokens-channel.md`:
a user id that is not a session no longer turns the session mode `off`; the request falls back to
its token's previous channel.

## Problem

The `claude cli trace` rule reads `metadata.user_id` and uses the whole value as the channel affinity key. Claude Code puts three identities in that field: a device id, an account id, and the session id. The session id is the conversation. The other two are not.

A client that is not Claude Code often sends a stable end-user id in the same field. Keying on it pins every conversation of that user to one channel. The engine already refuses that: it takes a session UUID only from Claude Code's two `user_id` forms, and leaves any other value unbound.

## Decision

When a rule's key source is the gjson path `metadata.user_id`, the cache key is the session UUID inside it, lowercased.

- The field has to be a JSON string. A JSON object is not Claude Code's form; its raw text is not parsed, so a nested `session_id` does not become the key.
- A JSON string (Claude Code 2.1.78 and later) yields `session_id` when that value is an 8-4-4-4-12 UUID.
- A legacy `user_…_session_<uuid>` value yields the same UUID.
- Any other value matches the rule, so the header template still applies, and then the session mode is `off`. Nothing is read or written in the affinity cache, and a retry is not blocked.
- `value_regex` still sees the raw field, before the session id is taken out.
- The key does not include the model. One Claude Code session stays on one channel across the models it calls. The engine, when the channel is the pool, still splits accounts by model.

Existing bindings were stored under the whole user id. After this server is released they miss once, the request takes the highest priority channel, and the next success stores the session id. Entries under the old key expire with the affinity TTL.

## Alternatives considered

A new key-source type would leave the live rule, which is stored in `channel_affinity_setting.rules`, on the whole user id until a second option write. Reading the session out of the path the live rule already uses changes the binding on the server release.

Keying on the session and the model would let a title or probe request in the same Claude Code session land on another channel. Channel affinity is there to keep the session on one upstream. Model splitting stays in the engine.

## Verification

`go test ./service/ -count=1 -run 'TestClaudeCodeSessionID|TestClaudeChannelAffinityBindsOnSessionID'`.

The parser cases match the engine's: the JSON form, the legacy form, an upper-case UUID, a plain end-user id, a `_session_` suffix without the `user_` prefix, and a non-UUID `session_id`. The binding test stores a channel under the session UUID and checks that two user ids with different device and account ids and that same session both select it, that another session does not, that `customer-42` selects nothing and records nothing while its header template still applies, and that a `metadata.user_id` JSON object with the same `session_id` selects nothing and does not overwrite that binding.
