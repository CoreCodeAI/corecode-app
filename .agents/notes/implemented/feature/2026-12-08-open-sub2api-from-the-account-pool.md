# Agent Note: Read Sub2API quota in the account pool tab

Status: implemented

## Problem

The relay uses Sub2API for account management. Operators need quota readings inside CoreCode to monitor the pool, while Sub2API's management console requires a separate tunnel and session.

## Decision

Keep `/site-insights?tab=pool` and `GET /api/site-insights/sub2api-quota` behind Root access. A master process collects the scoped Sub2API inventory and usage every five minutes through the private Docker network. A shared Redis claim coordinates concurrent relay colors. Every page reads the shared snapshot. The `Sub2APIQuotaKey` option holds an `adm_sc_` credential authorized for `accounts.read` and `accounts.usage.read` on Anthropic OAuth/setup-token and OpenAI OAuth accounts.

Return account IDs, provider, operational availability, quota windows, observation timestamps and collection status. Keep prior observations when one account fails. Preserve the last complete snapshot on a collection failure. A snapshot older than ten minutes and an observation older than fifteen minutes receive visible age warnings. A passed reset marks the window old. Missing quota remains unknown. Percentages remain per account because plan capacities differ.

The secondary management link opens `http://localhost:8080/admin/accounts` through `./tunnel.sh` for account changes. Usage limits are set in the tab itself ([note](2026-12-24-set-pool-account-limits.md)).

## Alternatives considered

A management-only link adds a separate login to routine quota monitoring. Browser requests to localhost depend on each operator's tunnel. A public management proxy exposes a credential-bearing service. Server-side collection uses the existing private network and isolates the scoped credential from browser responses. Forecasting needs provider-specific calibration and historical observations before account percentages can become comparable capacity.

## Rollout

Create the scoped credential and provision the server option, then release the CoreCode server and console. Sub2API v0.2.28 supplies the scoped inventory and usage endpoints. Redis retains snapshots across server replacement. Credential changes take effect on the collector's next minute tick.

## Consequences

Monitoring works with the CoreCode Root session. The management link still requires Sub2API sign-in. Collection freshness and provider sample freshness are independent. An operationally available account can have exhausted quota. This view reports both independently.

## Verification

`go test ./service -run '^TestSub2API' -count=1` covers pagination, batching, unknown readings, partial failures, sanitized output and shared Redis collection. `go test ./router -run 'Test(Sub2APIQuotaRequiresRootOpsRead|AccessTokenRouteRulesCoverEveryDashboardRoute)$' -count=1` covers Root access and token scope. The scoped production API returned five Anthropic OAuth accounts with five-hour observations and missing seven-day readings.
