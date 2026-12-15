# Agent Note: Enforce quote expiry during exchange rate backoff

Status: implemented

## Problem

After both sources failed, the first checkout rejected a day-old quote. The next checkout during the one-minute backoff reused the same expired quote.

## Decision

Check the age of a cached quote both during backoff and after the sources fail. Measure age after the fetch so a quote that just expired cannot price an order.

## Alternatives considered

Dropping backoff would retry both sources on every request during an outage.

## Consequences

A checkout needs a rate at most one day old throughout the backoff window. The configured retry cadence stays in effect.

## Verification

The base returned a nonzero rate on the second call. Check both the error and the unchanged source hit count. Repeat the local pricing and checkout tests five times with the race detector.
