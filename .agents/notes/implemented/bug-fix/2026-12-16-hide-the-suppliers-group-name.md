# Agent Note: Keep a supplier's group name inside the gateway

Status: implemented

## Problem

A customer's Claude Code showed this answer, from the `渠道满血Claude(可外接)` group:

```
Server error
No available channel for model claude-opus-5-5 under group
Claude 真0注入开透传-可蒸馏-特殊 (distributor) (request id: 20261216082826…).
Status: 503
```

That group is zzshu.cc's own; #41 draws from it. zzshu.cc runs new-api too, so its
"no channel for this model in this group" answer is worded exactly like ours, names its
own group, and `RelayErrorHandler` keeps the upstream's message. `ToOpenAIError` and
`ToClaudeError` masked upstream addresses but not this. The customer's own error log in
the console carried the same name, because `formatUserLogs` copies the stored content
as is.

A supplier's group name is not just noise: it says which supplier serves the group and
which of that supplier's pools it holds (`MAX`, `真0`, `可蒸馏`), and it appears in the
one place a customer reads when something fails.

## Decision

- **`kitutil.MaskGroupName`** removes the group from the two wordings new-api emits for
  this answer: English `No available channel for model <m> under group <g> (distributor|
  retry|<task-plugin text>|end of message)` and Chinese `分组 <g> 下模型 <m> …` /
  `分組 …` / `当前分组 <g> 下对于模型 <m> …`. A message with neither shape, or one that
  names a group some other way, is returned unchanged; `model_in_other_groups` (which
  names the customer's own available groups) has no closing marker and is therefore not
  touched.
- **Responses:** `ToOpenAIError` and `ToClaudeError` apply it, but only to errors whose
  text an upstream sent (`fromUpstream`: an openai, claude, gemini, rerank or upstream
  error type). This gateway's own messages keep their group: they name the group of the
  customer's own key, which the console shows on `/keys`. Masking sits after the address
  masking and before the request id is what a reader sees, so the resulting body reads
  `No available channel for model claude-opus-5-5 (distributor) (request id: …)`.
- **Task submissions:** a failed upload or poll for a video or image task quotes the
  upstream's error body (`extractUpstreamTaskError`), so `TaskErrorWrapper` masks the group
  too. `TaskErrorWrapperLocal` does not: those messages are this gateway's own and name
  the customer's group.
- **The customer's log view:** `formatUserLogs` (the customer's log list, a token's
  recent logs) and `StreamUserLogs` (the customer's export) mask the content they read.
  The stored row keeps the upstream's wording, so administrators, the site's insights
  and the error classification (`noChannelTemplates`) read it unchanged.

## Alternatives considered

- **Mask in `MaskSensitiveError`, which writes the stored row.** It also feeds the
  server log, the exports administrators read and the classification that counts
  no-channel refusals, so it would remove the name from the places it is useful without
  covering reads that skip that function.
- **Have the channel's error mapping rewrite the message.** A channel-level override is
  per channel and per model list; the same supplier can add a key tomorrow, and the leak
  is in every gateway's wording, not one channel's.

## Consequences

- A customer reading a no-channel 503 from any resold gateway sees the model and the
  status, not the supplier's group.
- `UPSTREAM_POOL_ERROR` in `relay-watch.py` still matches the masked text (its second
  branch, `No available channel … (distributor|retry)`); `UPSTREAM_GROUP` no longer finds
  a group there, and the alert drops the parenthetical that named it.
- This gateway's own `distributor` and `retry` messages are untouched; a customer still
  reads which of their own groups could not serve the model.

## Verification

- `relaykit/relayconvert/kitutil/group_test.go`: the English distributor, retry,
  task-plugin and request-id forms, the two Chinese forms, zzshu's older
  `当前分组 … 下对于模型 …` form, a message naming no group, and `model_in_other_groups`'
  wording.
- `relaykit/types/error_test.go` `TestUpstreamGroupNameStaysInsideTheGateway`: an
  upstream 503 loses the group in both protocols, and a locally worded
  `relay.retry_no_available_channel` keeps it.
- `router/upstream_no_channel_retry_test.go`: the body a client receives contains
  `No available channel for model gpt-4o-mini (distributor)` and not `welfare`.
- `model/log_format_test.go`: the customer's view masks the stored content; the
  administrator's view of the same row keeps it.
- `service/task_error_group_test.go`: an upstream's task failure loses the group, and a
  locally worded one keeps the customer's own.
- `go test ./model/ ./router/ ./controller/ ./service/` and `relaykit`'s `go test ./...`
  pass except `service`'s `TestUpstreamAddressesMaskOnlyConfiguredAddresses/
  environment_proxy_is_masked_on_a_preset_channel`, which fails the same way on the base
  commit in this shell.

## Rollback

Revert the commit: the masking is four call sites and one new function, and nothing
stored changes.
