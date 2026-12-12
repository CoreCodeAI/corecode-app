# Agent Note: Judge a refusal without a category as a lenient one

Status: implemented, pending merge

## Problem

The violation guard reads a refusal's category from `stop_details.category`. Since
2026-12-11 channel 35, the sub2api pool, has also served requests from Anthropic API key
relays (accounts `t1`–`t5.aarrp.com`). Those relays answer `stop_reason: refusal` but drop
`stop_details`: a plain request to `t2` returned neither key, streaming or not. sub2api
forwards the body unchanged, so new-api recorded the refusal with an empty category.

`LenientCategory("")` was false, so an empty category was judged the strictest way:

- it was never a client check, so auto mode's checks of a compacted session
  (`<tools-used-before-summary>…`) struck the customer;
- each incident suspended at once, with no warning first;
- `ban_strikes` (3 in production) would disable the account by it.

User 657 had 13 such records from 2026-12-11 to 2026-12-12: every one an auto mode check,
every one from an aarrp account. Six suspended the customer on 2026-12-12; an operator
lifted one at 10:25:37 CST and the next check suspended them 22 seconds later. Five other
customers were suspended the same way on channel 35, and channels 23, 25 and 26 have
empty categories this month too.

## Decision

- **An empty category is lenient whenever any category is.** `LenientCategory("")`
  returns true when `lenient_categories` lists something. Every caller goes through it,
  so an uncategorized refusal now becomes a client check when the client wrote it, warns
  before it strikes, holds its conversation until it is refused again, and reaching the
  ban count suspends and asks the operators instead of disabling.
- **With no lenient category configured it stays strict.** An operator who has turned
  warnings off keeps the old behavior.
- **The settings form says so.** The "Warn-first categories" description gains one
  sentence, in all eight locales.

## Alternatives considered

- **Fail over to another account in sub2api.** It would recover the category from an
  OAuth account, but it sends a request the upstream already refused to our own pool
  accounts, which is the cost the guard exists to limit.
- **A separate setting for the empty category.** Most categorized refusals in December
  were `reasoning_extraction`, `cyber` or `frontier_llm`, all lenient in production; a
  setting no one would set differently is not worth a form field.
- **Only stop the relays.** The owner keeps the aarrp accounts. Any other relay that drops
  the field would bring the problem back.

## Consequences

- A `bio` refusal through a relay that drops the category warns first instead of
  suspending. `client_check_limit` still stops a customer's checks after that many
  refusals, and the conversation stays held.
- Records keep the empty category; the console shows them as before.
- The aarrp hosts run cc-bridge, whose 0.11.1 dropped `stop_details`; 0.11.2 passes them on
  ([joe-alphafox/cc-bridge#16](https://github.com/joe-alphafox/cc-bridge/pull/16)). Once it
  serves, those refusals carry their category again.

## Verification

- `TestViolationStrikePolicy/…/a_refusal_without_a_category_is_judged_as_a_lenient_one`
  replays user 657's five checks with the production settings, then six of the
  customer's own refusals four hours apart (warn ×3, suspend ×3, account enabled), then
  one refusal with no lenient category configured (suspend). On `origin/main` it fails:
  the checks record `suspend, merged ×4` and the customer is suspended. With the empty
  case returning `true` regardless of the list, the strict assertion fails.
- It passes on SQLite, MySQL 8.4 and PostgreSQL 17.
