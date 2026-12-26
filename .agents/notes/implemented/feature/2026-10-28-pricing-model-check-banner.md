# Agent Note: Show the latest model check above the prices on /pricing

Status: implemented

## Problem

corecode-infra fingerprints every Claude model every 3 days with ModelTrace and publishes the report on `/docs/verify/#trace`. The owner wanted that evidence on `/pricing`, where customers choose a group and decide whether to trust the price.

## Decision

- `features/pricing/components/model-check-banner.tsx` sits above the price board in the same strip style as "Pricing rules". It reads `/docs/verify/model-trace/latest.json` from the same origin with `fetch` rather than the `api` instance, because the file is a static docs asset, not a new-api route, and must not trigger the API error handling.
- It lists each model that has at least one valid round and a fingerprint in ModelTrace's bank, and its mean Claude-family probability, formatted with `Intl` in the interface locale (`toIntlLocale`), with the run date. It also links the report: `/docs/verify/#trace` for zh and zh-TW, `/docs/en/verify/#trace` otherwise.
- A checked model the bank lacks is named in a sentence that says ModelTrace cannot judge it, without a figure. Its probability is not evidence either way: `/docs/verify/#trace` reports that real Claude Opus 5.5 answers fell from 99.8% to 11.5% once its fingerprint was removed. Beside models at 100%, a low figure reads as a fake. On 2026-12-25 `claude-sonnet-5-6` got 9%. The report keeps every figure and explains this.
- When the file is missing, malformed, or has no valid model that the bank covers, the banner keeps the description and the link. A fork or a fresh host without runs shows no figures, and never a broken table.
- The file's fields are a cross-repo contract, owned in corecode-infra `notes/workspace/implemented/feature/2026-10-28-pricing-shows-model-check.md`. The banner reads `date`, and `model`, `in_bank`, `rounds` and `claude` per model.

## Alternatives considered

- **Only a link.** Figures on the page carry the evidence; a link asks the customer to go looking.
- **Show the per-version probability (`self`).** `claude-fable-5-1` has no fingerprint of its own, so the column would be uneven. The banner shows the Claude family probability, and the report has the rest.
- **Leave out the models the bank lacks.** They are the newest ones, which customers look for first, and a silent gap would look like a hidden result.

## Verification

- `model-check-banner.test.tsx` covers the figures, skipping a model with no valid round, naming a model the bank lacks without a figure, the fallback on 404, on a malformed file and when the bank lacks every model, the zh and en report links, and French percent formatting after a language switch.
- `/pricing` on the dev server, with `/api` proxied to production and the summary of the 2026-12-25 production run as `latest.json`, at 1280 px (zh) and 390 px (zh, ru). There is no horizontal overflow, and the date and the model names stay on one line.
