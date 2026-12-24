# Agent Note: Set the pool accounts' usage limits in the account pool tab

Status: implemented

## Problem

The account pool tab shows how much of its 5-hour and 7-day windows each Sub2API account has used, but the share at which Sub2API stops an account could only be changed in Sub2API, as one percentage per platform for both windows. The operator wants a range from which each account draws its limit, set for every account or for one, with the two windows apart, without leaving the console.

## Decision

Sub2API owns the limits, draws from the ranges and stops the accounts. The console reads and writes them through the server and stores nothing of its own.

- `GET /api/site-insights/sub2api-limits` returns the ranges set per platform and per account and the limit in force for each account. `PUT …/platforms/:platform` and `PUT …/accounts/:account_id` replace both windows; null inherits. All three are Root only and call Sub2API with the existing `Sub2APIQuotaKey`. An access token needs `ops:read` or `ops:write`.
- The limits are read live, not from the five-minute quota snapshot, so a saved limit shows at once. A save also drops the snapshot's collection claim, so the next minute tick collects the accounts that the new limit paused or resumed.
- **Default limits** on the accounts panel edits the platform's ranges. Under each window's reading, a line shows the limit in force, the range it was drawn from and whether it is the account's own; selecting it edits that account.
- Before a save, the dialog counts the accounts taking traffic that have already used the range's lower bound, because Sub2API can stop all of them as soon as the limit is saved.

## Compatibility

Without the Sub2API routes, the panel says that this Sub2API version cannot set limits and otherwise works as before. A key without the two write permissions, `accounts.window_limits.write` and `accounts.window_limits.defaults.write`, still reads the limits, and a save names the missing permissions. Release Sub2API first, then the server, then the console.

## Alternatives considered

- **Ranges in new-api options, pushed to Sub2API.** Two stores of one setting can disagree, and a new window's draw would wait for new-api.
- **Stop routing to the pool from new-api.** new-api sees the pool as one channel and cannot leave out a single account.
- **A column for the limits.** It made the table wider than a 1440-pixel window. The limit is also easier to read next to the usage it applies to.

## Not done

The pool outlook, the runway and the dollars left still count each window to 100%, so with a lower limit they overstate what the pool will serve.

## Verification

`go test ./service -run Sub2API` covers the calls, the error messages and the dropped claim. `go test ./router -run 'Sub2API|AccessTokenRoute'` covers Root access, token scopes and validation. `web/src/features/site-insights/__tests__/sub2api-limits.test.tsx` covers the panel and the dialog. On 2026-12-24 the server and the built console ran against a local Sub2API: a default saved from a phone-sized page reached Sub2API, the snapshot was collected at the next minute tick, and an older Sub2API and a read-only key each gave their message.
