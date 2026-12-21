# Agent Note: Render manual thinking as adaptive where the model refuses it

Status: implemented

## Problem

A native `/v1/messages` request is forwarded with its thinking controls
untouched, so Claude-compatible proxies keep the controls they understand.
Opus 5.5 and Sonnet 5.5 refuse `thinking.type: "enabled"`: Anthropic answers
it with `claude-opus-5-5 requires adaptive thinking` (Sonnet 5.5: `requires
adaptive thinking or thinking.type=between_tools`). Some resellers accept the
old form anyway, so a client that sends it works on one channel and fails on
the next.

In the 30 days to 2026-12-21, production logged 117 such 400s for Opus 5.5
and 14 for Sonnet 5.5, across nine channels, the self-hosted Anthropic pool
included. The 吱吱鼠 channel #41 served the same customers without one. When
ai369 (#67) started sharing Claude traffic with #41 on 2026-12-20, a customer
whose client sends the budget form failed 20 times in a row: the session had
no affinity key, so the last-channel fallback held it on #67, and a 400 is
not retried. Their earlier reports on 2026-12-04 and 2026-12-10 were the same
refusal on #26 and #32.

## Decision

A capability flag, `rejectsManual`, marks Opus 5.5, Sonnet 5.5, Fable 5 and
Mythos 5. A native request with `thinking.type: "enabled"` to one of them
skips the passthrough and goes through the same renderer as a cross-protocol
request: thinking becomes adaptive, `budget_tokens` sets the effort unless
`output_config.effort` already names one, sampling controls the model refuses
are dropped, and `block_binding` is kept. The renderer records
`claude_budget_to_adaptive` in the request's conversion diagnostics.

The model is read the way the renderer reads it: the upstream name, or the
origin name when only that one is a known Claude model.

Since 2026-12-22 the flag also marks Opus 5.6 and Sonnet 5.6, and the renderer
covers `thinking.type: "disabled"` on the marked models, which refuse it too:
Opus 5.5, Opus 5.6, Sonnet 5.6, Fable 5 and Mythos 5 run adaptive at effort
`low`, their lowest thinking setting, and Sonnet 5.5 runs `between_tools`.
Sonnet 5.6 refuses `between_tools`, and both 5.6 models default to effort
`medium`. Before this the 5.6 names matched the Opus 5 and Sonnet 5 rules, which
allow `disabled`. A client that turned thinking off is billed for the little
thinking the model still does; the request failed otherwise.

## Alternatives considered

- **Return #67 to backup.** It hides the refusal only while #41 serves the
  request, and every other channel already refused it.
- **Rewrite every adaptive-capable model.** Opus 4.7, 4.8 and the earlier
  Claude 5 models still accept the old form, and Claude Code relies on that;
  no production request to them was refused this way.
- **Retry the 400 on another channel.** Only resellers that ignore the rule
  would succeed, and any upstream that follows Anthropic still fails.

## Consequences

Requests that could only fail now reach the model. Adaptive requests and the
models that accept manual thinking stay byte for byte as sent. Fable 5 and
Mythos 5 share Opus 5.5's thinking rules, so they are covered before a
customer meets the same refusal.

## Verification

`relay/channel/claude/adaptor_test.go` covers the rendering for both refusing
models, an effort the request names, a mapped model name, and unchanged
passthrough for adaptive thinking and for Opus 5, Sonnet 5 and Opus 4.7. The
two refusal tests fail on the base revision. The disabled cases are covered
there too, and `relaykit/relayconvert/reasoning/claude_test.go` covers the 5.6
rules.
