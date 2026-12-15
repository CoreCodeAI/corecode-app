# Agent Note: Allow independent credits on a stalled feed page

Status: implemented

## Problem

A retryable error on one total stopped the entire page. Other customers could wait through every retry.

## Decision

Keep the first error and hold the durable cursor. After a failure, allow only the first total for each previously unseen user on that page. Reuse cumulative credit and trade number idempotency. Send page alerts only after winning the cursor update.

## Alternatives considered

Advancing over the error could lose a credit. Allowing later totals for the same user could combine transfers, change a bonus tier or cause spurious alerts on replay.

## Consequences

Later pages and subsequent totals for the same user still wait for the failed page. A widespread database outage can cause additional attempts within the page. Cancellation stops further credit attempts.

## Verification

Injected a failed first top-up through GORM, retried twice and removed the fault. Verified two independent bonus calculations, one other customer credit, a fixed cursor and one page alert after recovery. Ran the chain deposit race suite and exercised the same case with SQLite, MySQL and PostgreSQL.
