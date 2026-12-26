# Agent Note: Charge nothing for an empty answer

Status: implemented

## Problem

An OpenAI-type upstream can end a stream in good order without a word in it. A Chat Completions
stream then carries usage with zero completion tokens, sometimes after a role chunk and a finish
reason. A Responses stream goes from `response.created` straight to `[DONE]`, or to a
`response.completed` without output. The customer was charged for the input. Claude Code and Codex
both ask again by themselves after such an answer, so the customer paid for both requests.

## Decision

- **An answer is empty when no event carried any part of it.** `OaiStreamHandler` and
  `OaiResponsesStreamHandler` look at every event and call `StreamStatus.MarkEmpty`. Reasoning, a
  tool call, an image, an event of a type the gateway does not know and an event that does not
  parse all count as part of an answer.
- **A reason keeps the charge.** `StreamStatus.Empty` does not hold after a failure, a cancellation
  or a limit the upstream reports, after the finish reasons `length` and `content_filter`, or when
  the client left.
- **Output tokens and hosted tools keep the charge.** Zero completion tokens alone would not do:
  without upstream usage an image or a Responses tool call settles with zero as well.
- **A request that asks for no output keeps its charge.** `max_tokens: 0` only warms the prompt
  cache, and it gets what it asks for. Free, it would let a customer write caches at the site's
  expense.
- **Settlement charges nothing, and the reservation goes back**, for a price per request as well.
  The usage log keeps the tokens, says that the answer was empty and sets `empty_answer`. The
  console does not rebuild the waived charge. An answer that
  [broke off](2026-12-26-charge-nothing-for-an-answer-that-broke-off.md) is logged as broken off,
  also when it was empty.
- **The client still receives the empty answer with status 200.** A chat stream with neither output
  nor usage remains an
  [upstream error](2026-12-12-fail-an-empty-upstream-stream-instead-of-billing-it.md), which the
  relay may retry.

## Alternatives considered

- **Retry on another channel.** The upstream reported usage and may charge for it, so each retry
  can cost the site another input. A Responses client has already received `response.created`.
- **Waive a `response.failed` without output too.** The upstream names a failure there, and its
  charge is a separate decision.
- **Cover the other paths.** Responses over WebSocket, where a request may set `generate: false`,
  Chat via Responses, Responses via Chat, the native Claude and Gemini handlers and answers that
  are not streamed charge as before. Empty answers hardly occur there.

## Consequences

- The site pays an upstream that charges for the input of an empty answer.
- Rows with `empty_answer` show which channel returns empty answers. A rising share is a fault of
  that channel. The stream status and the health metrics still count such a stream as a success.
- An upstream that reports zero completion tokens for an answer cut at once by the client's own
  stop sequence would make that request free.
- This replaces the `responses_empty_prompt_shadow` marker of
  [empty Responses streams](../feature/2026-12-16-mark-empty-responses-streams-for-reconciliation.md).
  To compare with a supplier's bill, take the rows with `empty_answer`.

## Verification

- `TestRelayChargesNothingForAnEmptyChatAnswer` and `TestResponsesSSEChargesNothingForAnEmptyAnswer`
  run the whole relay for Chat Completions, Messages and Responses clients and check the balance,
  the logged charge, the message and the end of the stream the client receives.
- `TestStreamIsEmptyOnlyWithoutOutputOrAReason` feeds both handlers 27 streams,
  `TestStreamStatusEmpty` covers the ways a stream can end, and
  `TestPostTextConsumeQuotaChargesNothingForAnEmptyAnswer` the settlement rules.
- 26 deliberate breakages, one per rule above, each failed a test that passes without it.
- Claude Code 2.1.354 and Codex 0.179.0 ran through a local gateway against an upstream whose first
  answer was empty. Both asked again by themselves. Before, both requests were charged. After, only
  the one with an answer was.
- `go test ./...` passed. In `web`, `vitest run src/features/usage-logs src/i18n`, `format:check`,
  `lint:check` and `typecheck` passed.
