# Agent Note: Keep an unkeyed Claude request on its token's channel

Status: implemented

## Problem

Two changes from the same week did not meet.
[Bind Claude channel affinity by session id](../feature/2026-12-04-bind-claude-channel-affinity-by-session-id.md)
turned the session mode `off` when `metadata.user_id` is not one of Claude Code's session forms.
[Keep a token on the channel that served it](../feature/2026-12-06-keep-a-token-on-the-channel-that-served-it.md)
added a per-token fallback for exactly the requests a rule cannot key, but a session mode of `off`
skips both reading and recording it. A body with no `metadata.user_id` at all never matched the
rule, so it never reached the fallback either.

Both kinds of request therefore took the weighted selection on every turn. In a group with two
channels at the same priority, one conversation alternated between upstreams. Each move rewrote the
whole prefix at the cache-write price. When the two upstreams handle the cache differently (one
writes every breakpoint for an hour), the client sees its usage switch from request to request.

## Decision

A request that a rule covers by model, path and user agent, but that yields no usable key, goes
through `preferLastChannelWithoutKey`:

- No pin is read or written. The pin key would be empty, or an end-user id, which #474 deliberately
  refuses as a key.
- The token's previous channel (`<token id>:<using group>:<model>`, `last_channel_ttl_seconds`) is
  preferred, and the channel that serves the request is recorded for the next one.
- When the key field was present but held no session, the rule's header template still applies,
  as before. When the field was absent, no template applies, as before.
- A `strict` rule is treated as `prefer`: there is no binding to insist on. A rule whose mode is
  `off`, such as the Codex rule, keeps the weighted selection.
- A later rule that can key the request wins over an earlier rule that cannot.

`RecordLastChannel` now requires only that a rule matched (the affinity meta exists), not that the
match carried a pin key.

## Alternatives considered

**Read `session_id` or `x-session-id` headers as the session.** Clients name these headers
differently and nothing checks that the value changes per conversation. A rule can still list a
header as a key source; this change keeps the fallback for clients that send nothing usable.

**Bind on the end-user id.** #474 rejected it: one id would hold every conversation of that user on
one channel across tokens for the pin's whole lifetime.

## Consequences

A token without a Claude Code session stays on one channel while it keeps calling within
`last_channel_ttl_seconds` (600), and moves when that channel fails with a server error or is
disabled. A large token running many conversations at once now concentrates on one channel instead
of spreading them. The decision log names `session_key_missing` and then
`last_channel_fallback`; the console shows those reasons as raw strings.

## Verification

`go test ./service/ -count=1`. `channel_affinity_last_channel_test.go` adds: a non-session user id
selecting the token's previous channel with the template applied and no pin under the id or an empty
key, another token with the same id not being bound, a body without the field getting the fallback
without the template, a strict rule degrading to prefer without skipping retries, an `off` rule
leaving no affinity context, and a later keyed rule's pin winning. Against the previous
`channel_affinity.go`, the first three and the updated session-binding test fail.
