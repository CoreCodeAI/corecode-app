# Agent Note: Answer count_tokens locally, outside the web limit

Status: implemented

## Problem

On 2026-11-30 a customer's Claude Code showed `429` with an empty body and "do not retry
before 15:18". `POST /v1/messages/count_tokens` had no route: the call fell to the web
fallback, which answered `404` and counted every call against `GlobalWebRateLimit`
(120 requests per 180 seconds per IP). One IP sent 191 calls in three minutes, so the last
71 were refused with a bare `429`. Twelve IPs sent 37 to 174 such calls in six hours.

## Decision

- Register `/v1/messages/count_tokens` to `controller.CountClaudeTokens`, which already
  returns `{"input_tokens": n}` from the local estimator.
- Register it after `TokenAuth` and before `TokenDailyQuota`, `UserConcurrencyLimit`,
  `ModelRequestRateLimit` and `LargeRequestBodyLimit`. The estimate reaches no upstream and
  costs nothing, so those guards of upstream capacity and spend have nothing to protect,
  and a burst of count calls must not use up the per-model window real messages need.
- `CountClaudeTokens` sets `ContextKeyOriginalModel` from the request body, since
  `Distribute` does not run on this route.

## Alternatives considered

- **Raise `GLOBAL_WEB_RATE_LIMIT`.** The calls would still return `404`, and the limit
  protects the web pages.
- **Return a fixed `200`.** Clients use the number to size prompts; a wrong one breaks
  their compaction.
- **Register it after `ModelRequestRateLimit`.** A client that counts before every message
  would burn the 150-request window on estimates.

## Consequences

- Authenticated callers get an estimate; an unauthenticated one gets the usual `401`.
- The estimate may fetch image URLs when `GET_MEDIA_TOKEN` is on, as the controller did
  before; the route is behind `TokenAuth`.

## Verification

- `TestCountTokensIsAnsweredLocallyWithoutLimits` sends five calls with the web limit set
  to two: all return `200` with positive `input_tokens`, no quota is charged and no
  upstream request is made.
