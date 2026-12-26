# Agent Note: Charge a refusal only when Anthropic bills it

Status: implemented

## Problem

A request Claude refuses was charged for its input and cache writes, whatever the reason.
Anthropic bills by a narrower rule
(`platform.claude.com/docs/en/build-with-claude/refusals-and-fallback/pricing`):

| Refusal | Billed |
| --- | --- |
| Partway through the response, in any category | The input, and the output up to the refusal |
| Before any output, in `bio`, `frontier_llm` or `reasoning_extraction` | Yes |
| Before any output, in `cyber`, `cryptanalysis` or `general_harms`, or without a category | No |

`usage` reports the tokens either way, and no field says which case applies. The page tells
clients to work it out from the category and from whether the model produced output.

## Decision

- **`refusal_billing_setting.unbilled_categories` lists the categories that are free before any
  output.** It defaults to the last row of the table, where `none` stands for a refusal without a
  category. The page says the billed categories can change, so the list is an option row that
  operators edit without a release. A category that is not listed is charged, so a new one costs
  the customer what it cost before until someone lists it. An empty list charges every refusal.
- **Settlement charges nothing, and the reservation goes back.** `PostTextConsumeQuota` sets the
  charge to zero after pricing. The usage log keeps the tokens and the category, and says that
  the model declined the request before any output.
- **A stream that ends in a refusal before its first content block counts no output.**
  `message_start` reports an output token or two before there is any, and the relay kept that
  count when the final one was zero. The refusal then looked like one partway through. A final
  count above the opening one still stands, because an upstream can leave the interrupted block
  out while billing for it.
- **The console does not rebuild a charge that was waived.** The cost check on a usage log would
  otherwise price the logged tokens and call the zero an adjustment.

## Alternatives considered

- **Leave refusals out of the usage log.** Customers could not see why a request ended, and the
  violation record would point at a request that is not there.
- **Decide by content alone.** With Resumable Messages on, Anthropic leaves the interrupted block
  out of `content`, so an empty response can still have billed output.

## Consequences

- An upstream relay that charges for these refusals is paid by the site, not by the customer.
  Clear the option to go back to charging them.
- The answer of a fallback model is unaffected. If the fallback refuses as well, the same rule
  applies to that refusal.
- `Refused but charged` in site insights counts charged refusals only, so it falls.

## Verification

- `TestRelayChargesARefusalTheWayAnthropicBillsIt` runs the whole relay for eight categories, with
  and without a stream, and for a refusal partway through. It checks the balance, the logged
  charge, tokens and message. Without the settlement change the unbilled categories fail; without
  the stream change every refusal before output fails on a stream.
- `TestRefusalBeforeOutputCountsNoOutput` covers the counts a stream can end with.
- `go test ./service/... ./controller/... ./relay/... ./setting/... ./model/... ./middleware/... ./router/...`
  and `go test ./...` in `relaykit` passed.
- In `web`, `vitest run src/features/usage-logs src/i18n`, `format:check`, `lint:check` and
  `typecheck` passed.
