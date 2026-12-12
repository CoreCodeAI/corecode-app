# Agent Note: Say a key-limit refusal is the key's limit, not the wallet

Status: implemented

## Problem

On 2026-12-12 user 5533 reported "token quota is not enough, token remain quota: $2.042008,
need quota: $2.248500" while the console showed a wallet of $411.76. The refusal was right:
the key `Image2` carried its own $30 limit with $2.04 left. The message was the bare English
string from `PreConsumeTokenQuota`. It never said the limit belonged to the key, so the
customer compared it with the wallet and read it as a billing bug. Every wallet and
subscription refusal already had a bilingual message naming its source and a next step.

## Decision

- `PreConsumeTokenQuota` returns a `*TokenQuotaError` carrying the key's name, remaining
  limit and the reservation. Its `Error()` is the old English text, so logs and other callers
  read the same.
- `BillingSession.tokenQuotaError` shows the customer `quota.token_insufficient` in the
  request's language: it names the key, says the limit is set on the key and is separate
  from the wallet, and points to `https://corecode.live/keys`. With no stated language it is
  Chinese followed by the English gloss, like the other quota refusals.
- The error code `pre_consume_token_quota_failed` and status 403 are unchanged.

## Alternatives considered

- **Reword the English string only.** Every other quota refusal is localized, and most of
  these customers read Chinese.
- **Charge the wallet past the key limit.** The limit is a control the customer set on the
  key; overriding it would defeat it.

## Consequences

- A client that matched the substring "token quota is not enough" in the message no longer
  finds it in the response; the code is the stable field. The realtime audio path in
  `service/quota.go` still returns the old English text.

## Verification

- `TestTokenQuotaErrorNamesTheKeyLimit` checks the English and bilingual text, a key whose
  name could not be read, the unchanged code and status, and that other reservation errors
  pass through. Disabling the wrap in `tokenQuotaError` fails it.
- `go vet ./service/ ./i18n/`; `go test ./service/ ./i18n/ ./controller/` pass.
