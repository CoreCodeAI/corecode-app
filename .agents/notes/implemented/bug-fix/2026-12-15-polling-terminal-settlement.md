# Agent Note: Keep channel lookup failures out of terminal billing

Status: implemented

## Problem

A local channel lookup error bulk-failed running tasks without guarding their status or settling them. A single poll handed an already failed task could also send a second refund.

## Decision

Return the lookup error on both paths and let polling retry. The timeout sweep handles long-lived outages. Skip terminal snapshots in the single poll and finalize only after winning the status transition.

## Alternatives considered

Refunding a lookup failure immediately would assume an upstream task had failed even though it might still finish.

## Consequences

Permanently missing channels depend on the timeout sweep. With timeouts disabled, affected tasks need operator review. A crash between the terminal update and the separate quota writes still requires reconciliation.

## Verification

Reproduced the bulk failure and duplicate refund on the original code. Tested both poll modes, a prior failure with a retained quota and the existing polling, timeout and billing suites. Repeated the focused regressions against all three database drivers.
