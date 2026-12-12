# Agent Note: Answer the Messages API as Anthropic does

Status: implemented

## Problem

A client of `/v1/messages` (the Anthropic SDKs, Claude Code) reads errors, IDs and headers
in Anthropic's form. The relay departed from it in ways a client could see:

- Upstream `Anthropic-Organization-Id` and `Anthropic-Workspace-Id` were copied to every
  non-streaming response, naming the pool account that served the request.
- Upstream `Anthropic-Ratelimit-*` headers were copied too. They report that account's
  limits, not the customer's.
- An error the relay wrote itself had `error.type` `new_api_error`, which no Claude client
  knows. A refusal before the relay (key, group, client gate, distributor) had the OpenAI
  shape, `{"error":{"message","type":"new_api_error","code"}}`.
- Every error message ended with ` (request id: …)`. Anthropic carries the ID in a
  top-level `request_id` field and a `Request-Id` header.
- An upstream 429 or 529 lost its `Retry-After`, so a client retried at once.
- Every response carried `X-New-Api-Version`, naming the software and its release.

## Decision

- **Upstream account headers are not copied** (`service.isUpstreamHostHeader`):
  `Anthropic-Organization-Id`, `Anthropic-Workspace-Id` and every `Anthropic-Ratelimit-*`.
  The customer's own limits answer 429 with `Retry-After`. The relay sends no
  `anthropic-ratelimit-*` of its own: production limits customers by concurrency, which
  Anthropic has no header for, and a made-up request budget would mislead a client's
  backoff.
- **Errors on `/v1/messages` are Anthropic-shaped everywhere.**
  `types.ClaudeErrorResponse` is `{"type":"error","error":{…},"request_id":…}` in
  Anthropic's field order. The relay's error writer, the stream error event
  (`helper.ClaudeErrorEvent`), `CountClaudeTokens`, the distributor's 404 and
  `abortWithOpenAiMessage` all use it on a Messages route (`isClaudeMessagesRequest`).
  The message carries no request ID; other formats keep the suffix.
- **Only Anthropic's error types reach a Claude client.** `new_api_error`, like the
  `upstream_error` placeholder before it, becomes the type of the status
  (`ClaudeErrorTypeForStatus`); 402 is `billing_error`, 403 `permission_error`. The OpenAI
  `code` (`access_denied`, `model_not_found`) is not in the Anthropic body; the message
  states the cause and the error log keeps the code.
- **`Request-Id` names the relay's request.** `middleware.RequestId` sets it beside
  `X-Oneapi-Request-Id`, which stays because the edge access log in corecode-infra reads it.
  An upstream's `Request-Id` is not copied over it; it becomes the logged upstream request ID
  when the upstream sent no `X-Oneapi-Request-Id`.
- **The last upstream error's `Retry-After` is repeated** on a final 429, 503 or 529
  (`service.WriteUpstreamRetryAfter`), unless the relay set its own.
- **`X-New-Api-Version` is gone.** No client or script reads it; `/api/status` still
  reports the version to the console.

## Alternatives considered

- **Forward the upstream's `Anthropic-Ratelimit-*`.** Rejected: they describe one pool
  account, the next request may use another, and across requests they map the pool.
- **Rename `X-Oneapi-Request-Id` to `Request-Id`.** Rejected for now: the edge access log
  and corecode-infra's runbooks key on the old name. Both headers carry the same ID.
- **Send malformed requests upstream so the upstream writes the error.** Rejected: it spends
  pool-account requests on bodies the relay can answer, and unusual traffic is a risk signal
  for a subscription account.

## Consequences

- corecode-infra's API docs described the relay's own refusals as `new_api_error` with the
  ID at the end of `message`. They change in the same release; the order is in corecode-infra
  `notes/workspace/implemented/feature/2026-12-12-answer-the-messages-api-as-anthropic-does.md`.
- A client that parsed ` (request id: …)` out of a Messages error message finds the ID in
  `request_id` and the `Request-Id` header instead.

## Tests

- `service/http_upstream_header_test.go`: account and rate-limit headers are dropped in any
  case; the relay's `Request-Id` survives an upstream one.
- `controller/relay_stream_test.go`, `controller/relay_count_tokens_test.go`: the exact body,
  field order and `request_id` of a validation error, a stream error event and a count_tokens
  error.
- `middleware/claude_code_client_test.go`, `codex_client_test.go`,
  `distributor_unknown_model_test.go`, `distributor_unservable_model_test.go`: gate and
  distributor refusals on `/v1/messages` are Anthropic-shaped; other paths keep their codes.
- `middleware/request_id_test.go`, `service/error_test.go` (`TestWriteUpstreamRetryAfter`),
  `relaykit/types/error_test.go`.
