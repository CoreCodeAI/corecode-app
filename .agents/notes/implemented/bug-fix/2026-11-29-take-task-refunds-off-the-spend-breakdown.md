# Agent Note: Take task refunds off the spend breakdown

Status: implemented

## Problem

On 2026-11-28 one customer's usage log showed $17.6 of `seedance-2.5-720p-fixed` with the
refund taken off, but the log page's spend breakdown showed $26.4 and three requests. The
breakdown, the dashboard flow charts, the model rankings and the site-insights customer
figures read `quota_data`, the hourly rollup. Only charges were written there:
`RecordTaskBillingLog` called `LogQuotaData` for `LogTypeConsume` alone, so every refund
of a failed asynchronous task, and the refund half of a task settlement, stayed counted
as spend.

## Decision

- `RecordTaskBillingLog` also writes a refund to `quota_data`, through a `Refund` flag on
  `QuotaDataLogParams`. `LogQuotaData` stores it as negative quota with a count of zero.
- A refunded request stays a request. `RefundTaskQuota` already keeps the user's request
  count and takes back only the quota, and the rollup now does the same.
- A refund is written only while consume logs are on. With them off, no charge reached
  `quota_data`, so a refund would have nothing to cancel.
- The refund lands in the hour it happened, like its log row. A refund that comes in the
  hour after its charge makes that hour's bucket for that key and model negative.

## Alternatives considered

- **Subtract refunds from `logs` when reading the breakdown.** That would need a scan of
  `logs` on every popover open, the read the rollup exists to avoid, and the charts and
  rankings would still disagree with it.
- **Count a refund as minus one request.** The breakdown would then show two requests for
  three submitted videos, and it would disagree with the user's request count.

## Consequences

- From this release on, the breakdown and the charts show spend net of refunds.
- Rows written before the release are not corrected. Fixing them means writing negative
  rows from the existing refund logs, which is a separate data change.
- A positive settlement (`RecalculateTaskQuota` charging more) still adds a request to the
  rollup, as it did before. That is unchanged here.

## Verification

- `TestTaskRefundIsTakenOffTheSpendBreakdown` charges three videos, refunds one, and reads
  the user's breakdown through `GetFlowQuotaData`: 8,800,000 quota and three requests. On
  `origin/main` it fails with 13,200,000, the figure production showed.
- `go vet ./...` and `go test ./...` pass, with the `web/dist` placeholder CI uses.
