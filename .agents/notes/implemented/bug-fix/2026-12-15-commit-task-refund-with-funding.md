# Agent Note: Commit a task refund with its funding change

Status: implemented

## Problem

The task quota flag was cleared after crediting the wallet or subscription. A failed write or a second copy of the same task could leave the credit available again. The wallet credit could still be waiting in an in-memory batch when the flag cleared.

## Decision

Claim the task by row, user, status and expected positive quota. In the same database transaction, apply the existing bounded wallet update or subscription delta. Synchronize the wallet cache after a confirmed commit. A subscription refund requires the same owner, sufficient usage and no recorded reset after submission. An unmatched update rolls back the marker for reconciliation. Resets without a timestamp change cannot be distinguished from ordinary use when sufficient quota remains. Only the winning caller adjusts the remaining counters and writes a refund log.

## Alternatives considered

A status check before a separate credit still permits two stale readers. Replaying old flagged tasks could duplicate a credit issued before this change.

## Consequences

A task wallet refund now writes synchronously even with batching enabled. Token balances, usage counters, cache updates and logs are subsequent operations. A crash before the transaction or after it still requires reconciliation. This change never scans historical tasks.

## Verification

Two copies of a wallet task originally took a 10000 balance to 12400 instead of 11200. Check wallet and subscription retries, a missing subscription and a full wallet on SQLite, MySQL and PostgreSQL. Four concurrent database calls in the MySQL and PostgreSQL fixtures produced one winner.
