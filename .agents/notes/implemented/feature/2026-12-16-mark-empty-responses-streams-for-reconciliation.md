# Agent Note: Mark empty Responses streams for supplier reconciliation

Status: implemented

Superseded on 2026-12-26 by [charge nothing for an empty answer](../bug-fix/2026-12-26-charge-nothing-for-an-empty-answer.md): these streams are no longer charged, and `empty_answer` in the usage log replaces the marker.

## Problem

A supplier can end a Responses stream with `[DONE]` after a failed attempt without
sending a protocol result. `ResponsesUsageAccumulator.Finish` can then charge the
estimated prompt. The consume log's `usage_billing_path=upstream` does not prove
that the supplier reported usage or charged for it.

In a sample matched by upstream request ID, the supplier charged for all 12
interrupted requests but none of the 13 with `done` and no protocol result. The
historical logs do not preserve enough event detail to replay the exact rule.

## Decision

The native `/v1/responses` SSE handler tracks streams containing only recognized
startup metadata or an untyped error envelope. Only `[DONE]` without a protocol
result, scanner errors or client cancellation qualifies. Unknown payloads, usage
objects and output items exclude the stream even when the text count is zero.

After settlement, `PostTextConsumeQuota` sets
`other.admin_info.responses_empty_prompt_shadow` to `true` for positive charges
on these estimated prompts with no completion tokens, fixed price or tool
surcharges. It records no frame content. The marker does not change the usage,
stream outcome, charge or refund policy.

## Alternatives considered

Waiving every zero-output estimate would also waive input charges when the
client disconnects or the upstream closes early. Inferring eligibility from the
end reason alone would miss tool calls and non-text output.

## Verification

`TestResponsesSSEEmptyPromptShadow` checks the HTTP stream, wallet, API key,
consume log and user-visible projection. For a cost comparison, join marked
consume rows to the supplier's request ID using `upstream_request_id`. Check all
attempts for a charge. An unmatched ID is unknown, not a zero-cost request.
