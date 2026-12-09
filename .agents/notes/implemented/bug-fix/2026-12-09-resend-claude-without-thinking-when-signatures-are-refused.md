# Agent Note: Resend a Claude request without thinking when its signatures are refused

Status: implemented

## Problem

On 2026-12-09, customer #6261 reported that Claude Fable 5.2 at the highest effort kept
"reconnecting". From 14:38 CST every request in one long conversation (16–23 MB bodies, no
`metadata.user_id`) failed with
``status_code=500, messages.N.content.0: Invalid `signature` in `thinking` block``. Each
attempt took about 46 s, and new-api retried it on channel 26, then 39, then 26. Claude Code
reads a 500 as retryable, so the customer saw it reconnect for minutes on every turn.

A thinking block verifies only on the upstream account that signed it. Channels 26 and 39 are
two 吱吱鼠 keys on the same base URL and refuse different blocks (`messages.11` on 26,
`messages.25` on 39). Channel 26 alone also refused histories before 39 existed, so one key
already mixes accounts. Over the 24 hours to 12-09 17:00 CST, 19 accounts hit the error,
almost all after their conversation had run on two backends (24 and 26, or 26 and 39). Once a
history carries a block the serving account cannot verify, resending the same body fails on
every channel, so neither retries nor channel affinity can recover the conversation.

## Decision

`ClaudeHelper` (`relay/claude_handler.go`, helpers in `relay/claude_thinking_retry.go`):

- When the upstream answers any error status whose body says the thinking signature is
  invalid, and the history carries a thinking block, the body is sent once more on the same
  channel without any `thinking` or `redacted_thinking` block. This is the first recovery the
  Claude API documents for this error. Removing all thinking blocks keeps the history valid,
  and each turn's `text` and `tool_use` blocks stay.
- `relaycommon.StripThinkingBlocks` splices the blocks out of the body's bytes instead of
  re-marshaling it, so `system`, `tools` and the rest of the body stay byte-identical and keep
  their cached prefix. An assistant turn holding only reasoning is dropped.
- The conversation is remembered in process memory (LRU of 20,000, 6 h), keyed by token and
  the hash of its first thinking block's signature, because the client replays that block on
  every later turn. Those turns are sent without thinking blocks from the start, saving one
  refused round trip each.
- The admin log records `thinking_signature`: `stripped` for a resent attempt, `pre_stripped`
  for a turn sent without the blocks from the start.

## Alternatives considered

- **Pin the conversation to one channel.** That cannot help when one key mixes accounts, as
  channel 26 does. A request without a session key also falls back to a pin shared by every
  conversation on its token.
- **`thinking.block_binding.prefix_mismatch_behavior: "drop_block"`.** That setting covers a
  history edited after signing, not a block signed by another account. Resellers may also
  reject the beta header.
- **Return a 400 so the client fails fast.** The customer would still lose the conversation.

## Consequences

A stripped turn runs without the reasoning of earlier turns, and its first resend rewrites the
prompt cache from the first removed block onward. A restart forgets the remembered
conversations, which costs each of them one more refused attempt.
