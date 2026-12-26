# Agent Note: Fail an empty upstream stream instead of billing it

Status: implemented

Superseded in part on 2026-12-26 by [charge nothing for an answer that broke off](2026-12-26-charge-nothing-for-an-answer-that-broke-off.md): a started Responses stream that broke off owes nothing.

Superseded in part on 2026-12-26 by [charge nothing for an empty answer](2026-12-26-charge-nothing-for-an-empty-answer.md): upstream usage without any output is no longer charged, and `inspectStreamChunk` replaces `streamChunkCarriesOutput`.

## Problem

Channel #21 is an OpenAI-type channel to a third party that serves Gemini models. When its own
upstream answers 429, the supplier retries about three times, about 10 s each, then answers 200
with an SSE stream that carries no content, no tool call and no usage, and ends with `[DONE]`.
The supplier charges nothing for these. `OaiStreamHandler` found no usage in the stream, counted
the empty text locally and billed the estimated prompt with zero completion tokens. The log rows
show `stream_status.end_reason=done`, `status=ok`, `admin_info.local_count_tokens=true` and
`completion_tokens` 0. From 12-01 to 12-12 this billed 1,244 empty requests, $504, across about
70 users. The requests came as Gemini native (`:streamGenerateContent`), Claude Messages and
OpenAI chat; all three reach this channel through `OaiStreamHandler`.

One row on 12-12 carried the request policy decision `stream_not_successful` and was still billed.
`MarkRequestPolicySuccess` runs in the relay loop only after the handler returned without error,
which is after `PostTextConsumeQuota` settled the quota and wrote the consume log. The decision
labels the request policy trail; nothing reads it to refund, so a stream judged unsuccessful there
keeps its charge.

## Decision

- `OaiStreamHandler` holds each chunk back until one carries output or usage, then forwards the
  held chunks in order and streams the rest as before. `streamChunkCarriesOutput` decides per
  chunk: upstream usage that `service.ValidUsage` accepts, Completions `text`, or a `delta` or
  `message` field other than `role` whose value is not `null`, `""`, `[]` or `{}`. Text, reasoning
  and tool calls count, and so do fields the gateway does not model (images, a legacy
  `function_call`). A chunk that does not parse counts as output.
- When the stream ends and no chunk carried output or usage, the handler returns
  `empty_response` with status 502 and writes nothing. The relay loop then refunds the
  pre-consumed quota through `RefundFailedRequestBilling`, and `DecideRelayRetry` retries a 502
  on another channel while the client has received no output
  ([keepalive pings do not count](2026-12-24-retry-after-only-keepalive-pings.md)). When no
  attempt answers, the client receives the localized `relay.upstream_empty_stream` message: a
  JSON error when nothing was written, or an error event on the stream when a keepalive ping
  already committed it, and the request is not billed.
- A stream the client left first (`client_gone`) keeps the old settlement: the upstream was cut
  off and may have charged for the prompt.

## Alternatives considered

- **Bill nothing but keep the 200.** The client would still get an empty answer and the request
  would never be retried. Returning an error lets the existing retry and channel switch work.
- **Decide emptiness from the locally counted text.** `processTokenData` reads chunks only for
  Chat Completions and Completions relay modes; a Messages request runs with relay mode 0 and a
  Gemini request with `RelayModeGemini`, so their counted text is always empty. The detector
  parses the chunk itself for that reason.
- **Forward chunks as they arrive and only refuse to bill.** The upstream's first chunk (the
  assistant role) would commit the response, so no empty stream could be retried.

## Consequences

- An empty stream from any OpenAI-type channel is an upstream error: it is logged as a failed
  attempt with `empty_response`, refunded, and retried within the retry budget. It does not
  disable the channel: 502 is not an automatic-disable status and the message matches no
  disable keyword.
- The leading role-only chunk now reaches the client together with the first output chunk
  instead of on its own.
- A stream with output or upstream usage settles as before, including upstream usage with zero
  completion tokens.
- Out of scope: the native Responses stream (`OaiResponsesStreamHandler`) and Chat via Responses
  (`OaiResponsesToChatStreamHandler`) follow the Responses accumulator's rule that a started
  stream owes its prompt unless the upstream reported a failure. Responses via Chat
  (`OaiChatToResponsesStreamHandler`) has the same fallback as `OaiStreamHandler`, but only the
  advanced custom channel type reaches it.
- Not changed here: a Messages or Gemini request over an OpenAI-type channel whose stream has
  text but no upstream usage still bills zero completion tokens, because `processTokenData`
  skips those relay modes.

## Verification

- `TestEmptyStreamIsAnUpstreamErrorBeforeAnyWrite` (`relay/channel/openai/stream_tool_billing_test.go`)
  runs three empty streams (role then stop, all-zero usage, `[DONE]` only) for each client
  format: OpenAI chat, Claude Messages and Gemini native. Each must return `empty_response` with
  502, return no usage, leave the writer unwritten, and get a `retry` decision. Against `main`
  all nine cases fail on "an empty stream must not settle as a success".
- `TestStreamWithOutputOrUpstreamUsageIsBilled` runs content, reasoning, a tool call, and
  upstream usage of 12 prompt and 0 completion tokens through the same three formats. Each
  settles with usage and writes to the client. It passes on `main` and with the change.
- Mutations: forwarding chunks without holding them fails the unwritten-writer assertion for the
  OpenAI and Claude role-then-stop cases; counting `role` as output fails six empty cases; a
  detector that ignores `delta` fails the nine output cases.
- With `web/dist/index.html` stubbed as CI does, `go vet ./...` and `go test ./...` pass in the
  root module.
