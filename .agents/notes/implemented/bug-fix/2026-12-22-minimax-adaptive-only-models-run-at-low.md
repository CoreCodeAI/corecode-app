# Agent Note: Run adaptive-only MiniMax models at low when thinking is off

Status: implemented

## Problem

MiniMax-M4 and MiniMax-M3.1-Flash refuse a request that turns thinking off:
`requires adaptive thinking; reasoning effort none is not allowed (2013)`. In
the seven days to 2026-12-22, production logged 153 such 400s, 142 for M4 and
11 for M3.1-Flash, on `/v1/chat/completions` and `/v1/messages`. A 400 is not
retried, so the customer's request failed.

## Decision

The OpenAI-compatible adaptor, which serves both models, replaces "thinking
off" with effort `low` for these two models. It covers `reasoning_effort` or
`reasoning.effort` `none`, `thinking.type: "disabled"` and
`enable_thinking: false`, on chat, Claude and Responses requests. An effort the
request names beside an off switch is kept, and only the switch is dropped.
Usage logs record the effort sent.

This is the rule Claude models that refuse `disabled` already follow
(`2026-12-21-adaptive-only-models-take-no-manual-thinking.md`). The customer is
billed for the little thinking the model still does; the request failed
otherwise.

## Alternatives considered

- **A parameter override on the channel.** Each channel serving the models
  would need its own copy, and a new one would miss it.
- **Drop the control and send no effort.** The model would think at its default
  strength, further from what the client asked for.
- **Effort `minimal`.** Production has no successful request at `minimal`; both
  models served `low`.
- **Include MiniMax-M3.** Production has no such refusal from it.

## Consequences

Other models and other efforts are sent as before. A channel that passes the
body through unchanged, or a parameter override that writes `none`, still gets
the refusal.

## Verification

`relay/channel/openai/adaptive_only_test.go` covers each field and protocol, and
the requests that must stay unchanged. Its thinking-off cases fail without the
change.
