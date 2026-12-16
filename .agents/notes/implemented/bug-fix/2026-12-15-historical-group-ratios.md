# Agent Note: Preserve billed rates in cost allocation

Status: implemented

## Problem

Aggregated quota retained charges alone. Reading older periods after a rate change moved costs between groups even when no new transactions arrived.

## Decision

Add two zero-default counters to quota_data. RatedQuota tracks the signed charge with a recorded ratio. ListQuota adds each signed charge divided by its own ratio. Update both in the hourly cache, database increments and refund path. Read the remaining legacy amount with the current ratio.

## Alternatives considered

Storing only the latest hourly ratio would lose changes within an hour. Rebuilding from full logs on every view would add an unbounded read.

Both Midjourney submit paths snapshot the billing group and effective ratio alongside the charge. A later refund uses the stored values. Rows predating these columns have unknown ratios.

## Consequences

The change is additive for rolling upgrades and leaves existing rows as estimates. Requests written by older binaries during rollout use the fallback. This is allocation metadata and never controls a customer debit.

## Verification

Tested mixed rates, refunds across flushes and legacy fallback with SQLite, MySQL and PostgreSQL. Ran migrateDB twice on fresh schemas and on schemas created by 22b94c7f8, checking old values, default counters, indexes and primary keys. Ran finance panel tests, type check, lint and format checks.
