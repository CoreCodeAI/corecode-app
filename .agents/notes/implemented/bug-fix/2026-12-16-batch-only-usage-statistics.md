# Agent Note: Batch only usage statistics

Status: implemented

## Problem

A worker can lose pending balance writes between flushes. Disabling its writer also makes per-request user and channel statistics synchronous.

## Decision

Interpret `usage` on the existing `BATCH_UPDATE_ENABLED` startup switch before workers start. Keep wallet and token mutations on the synchronous path. Only user usage, request counts and channel usage enter the existing writer and its shutdown flush. Token usage changes with its balance.

## Alternatives considered

Reducing the flush interval leaves a balance loss window. Changing the writer while requests run can strand pending deltas.

## Consequences

`true` retains the original full batch mode. Other values, including `false`, keep synchronous writes. Counter deltas can still be lost on abrupt termination. An older binary treats `usage` as synchronous.

## Verification

`TestUsageOnlyBatchPersistsBalancesBeforeFlush` reads the wallet, token and counters before and after shutdown flush. Run the existing reserve and failure tests too.
