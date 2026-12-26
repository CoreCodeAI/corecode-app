# Agent Note: Charge nothing for an answer that broke off

Status: implemented

## Problem

The terms say that a failed request is not charged. A stream that lost its upstream in the middle
of an answer was charged all the same, for its input and for the output that had arrived. Claude
Code asks again by itself after such a break, so the customer paid for both requests.

## Decision

- **`StreamStatus.CutOff` decides.** It holds when the protocol names its end
  (`RequireTerminal`), that end never came, and the stream ended by EOF, a read error, the
  streaming timeout or a panic in the relay. A client that left keeps its charge.
- **The end of the answer counts, not the end of the connection.** A Claude stop reason and a chat
  finish reason complete the answer for the client, so a connection lost after them changes
  nothing. A chat usage chunk without choices follows the answer and counts as its end too, for
  upstreams that send no finish reason. Usage that runs along with the text does not.
- **A client that stops reading keeps its charge.** The upstream waits behind it and may drop the
  connection. The relay marks a stream on which one event took longer than
  `helper.ClientStallLimit` to deliver.
- **Settlement charges nothing, and the reservation goes back**, as for a refusal Anthropic does
  not bill. The usage log keeps the tokens, names no surcharge, says that the answer broke off,
  sets `cut_off`, and reports the stream as failed even when the upstream closed it cleanly. The
  console does not rebuild the waived charge.
- **Chat via Responses, Responses via Chat and Claude as Responses now record how an answer
  ended.** They did not, so the rule could not have told a finished answer from a broken one. The
  health metrics see broken streams on these paths as well.

## Alternatives considered

- **Go by the end reason alone.** A read error can follow a complete answer, and a clean EOF can
  come in the middle of one.
- **Charge for the output that arrived.** A coding agent discards a partial answer and asks again.
- **Include failures the upstream reports**, such as `response.failed` after some output. They keep
  the charge they had; waiving them is a separate decision.

## Consequences

- The site pays an upstream that charges for a stream it broke off.
- An upstream that ends complete answers without a finish reason, a usage chunk, a terminal event
  or `[DONE]` would be free for customers. Its rows carry `cut_off` and its health samples fail, so
  look for both after adding a channel of a new kind.
- Handlers that do not require a terminal event (xAI, Baidu, Dify, audio, images) charge as before.
- `failed_billed` in site insights counts charged requests only, so it falls.
- This replaces one sentence each in
  [the cache-read floor](2026-10-29-floor-a-client-gone-before-usage.md) and
  [empty upstream streams](2026-12-12-fail-an-empty-upstream-stream-instead-of-billing-it.md): an
  upstream break no longer bills the estimated prompt.

## Verification

- `TestRelayChargesNothingForAnAnswerThatBrokeOff` runs the whole relay for a connection lost, a
  stream closed and an upstream gone silent midway, for a connection lost or closed after the stop
  reason, and for a client that leaves. It checks the balance, the logged charge, message and
  stream status.
- `TestResponsesInterruptedStreamHealth` and `TestResponsesWebSocketCloseCodes` check the balance
  for native Responses over SSE and WebSocket, including a client that stopped reading.
- `TestStreamIsCutOffOnlyBeforeTheAnswerIsFinished`, `TestClaudeResponsesStreamIsCutOffOnlyBeforeTheStopReason`
  and `TestGeminiStreamIsCutOffOnlyBeforeTheFinishReason` cover the other handlers.
- 19 deliberate breakages, one per rule above, each failed a test.
- Claude Code 2.1.358 ran through a local gateway against an upstream that broke off its first
  answer. Before, the broken request and the repeat were both charged. After, only the repeat was.
  With the connection lost after the stop reason, Claude Code kept the answer, made one request,
  and paid the same before and after.
- `go test ./...` passed. In `web`, `vitest run src/features/usage-logs src/i18n`, `format:check`,
  `lint:check` and `typecheck` passed.
