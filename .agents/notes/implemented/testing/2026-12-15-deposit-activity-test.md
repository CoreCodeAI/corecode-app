# Agent Note: Isolate the activity pass clock between deposit tests

Status: implemented

## Problem

Rapid reruns shared a two-second activity pass cooldown. The next independent database showed a confirmed transfer as crediting.

## Decision

Give the transfer lifecycle test a fresh last-pass timestamp and restore it in cleanup.

## Alternatives considered

Sleeping for the interval slows the suite and hides the dependency on test order.

## Consequences

The fixture is local to its test. The service still uses its existing runtime settings.

## Verification

Repeat TestChainDepositActivityFollowsATransferToItsCredit three times on the base and run all chain deposit tests five times with the race detector after the fix.
