# Agent Note: Load comparisons behind their current overview data

Status: implemented

## Problem

Six preceding-period queries competed with eight current views on a cold overview, even though deltas need the current values first.

## Decision

Enable each comparison after its matching current query settles. Keep the shared query keys, refresh intervals and cache policies. An error also releases the matching comparison.

## Alternatives considered

Waiting for all current queries would let a single slow service delay every comparison.

## Consequences

A cold opening starts six fewer queries at once. Comparisons may arrive later. Returning to cached views can still show both values immediately.

## Verification

Hold the finance query open, fail risk, and verify the other five comparisons start. Release finance and check that the sixth comparison runs once.
