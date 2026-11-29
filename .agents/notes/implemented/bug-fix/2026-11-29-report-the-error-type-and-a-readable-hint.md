# Agent Note: Report Anthropic's error type and a readable hint

Status: implemented

## Problem

A customer whose Claude Code session had been continued on another provider got a
`400` from `/v1/messages` whose `error.type` was the literal string `"<nil>"`, and whose
only explanation of the cause was a Chinese hint. A non-Chinese reader could not act on
either part.

`relaykit/types/error.go` built the Claude envelope with
`Type: fmt.Sprintf("%v", openAIError.Code)`. Anthropic-shaped upstream errors carry
`invalid_request_error` in `type` and no `code`, so the nil `Code` printed as `<nil>` and
Anthropic's own type was dropped. The hint was a hardcoded Chinese constant, unreachable
for readers of other languages.

## Decision

- `ToClaudeError` keeps the upstream `Type` when it is a real Anthropic type (`upstream_error`
  is the gateway placeholder and counts as absent), and otherwise derives the type from
  the HTTP status through `claudeErrorTypeForStatus` (400 `invalid_request_error`,
  401 `authentication_error`, 403 `permission_error`, 404 `not_found_error`, 413
  `request_too_large`, 429 `rate_limit_error`, 529 `overloaded_error`, 5xx `api_error`).
  The value is never `<nil>`, and every place that returns a Claude envelope goes through
  this one path.
- The hint moved into the locale files as `relay.thinking_signature_hint` with an English
  `relay.thinking_signature_hint_gloss` in `en`, `zh-CN` and `zh-TW`, and is translated
  with `i18n.TBilingual` like the quota refusals. A reader who states a language gets the
  hint in it; a reader who states none gets the Chinese text with the English gloss.
- `RelayErrorHandler` takes `*gin.Context` instead of `context.Context` so the hint can see
  the request's language. All thirteen callers are gin handlers and pass their `c`; the
  error logger keeps its context through `c.Request.Context()`.

## Alternatives considered

- **Append an English sentence to the Chinese constant in `service/`.** That leaves the
  hint outside the locale mechanism every other API-facing message uses, so it cannot be
  translated and the Chinese-only case returns for readers of other languages.
- **Special-case the nil `Code` while keeping `%v`.** The upstream `type` still would not
  reach the customer, and the same envelope builds in other handlers would keep the old
  shape.

## Consequences

- Error types for Claude clients now match the upstream status, which clients already use
  to decide whether a retry makes sense.
- The duplicate-hint guard matches the fixed markers `CoreCode 提示：` and `CoreCode notice:`
  rather than the whole hint, because the hint text now depends on the reader's language.
  Rewording the hint must update those markers.
- The response text now depends on `Accept-Language` (or the saved language); a reader who
  states no language still sees both scripts.

## Verification

- `go test ./service/ ./i18n/` — pass.
- `(cd relaykit && go test ./types/)` — pass.
- `go build ./controller ./relay/...` — pass.
- `TestRelayErrorHandlerHintsInvalidThinkingSignature` covers an upstream 400 with
  `invalid_request_error` (kept), a plain-string error body, an unrelated 400 (no hint),
  and a missing type (status fallback, never `<nil>`), in both the Claude and OpenAI
  renderings.
- `TestThinkingSignatureHintFollowsTheReaderLanguage` covers `en-US`, `zh-CN`, a language
  other than Chinese (`ru-RU` reads English), and no language (Chinese plus the gloss).
- `TestClaudeErrorTypeComesFromTheUpstreamOrTheStatus` covers the status fallback for
  400/401/403/404/413/429/500/529 and the `upstream_error` placeholder.
- `TestUpstreamAddressesMaskOnlyConfiguredAddresses` fails on a machine whose lowercase
  `https_proxy`/`all_proxy` are set, because `httpproxy` reads the lowercase form first;
  with those unset, `go test ./service/` passes. This is unrelated to the change.
