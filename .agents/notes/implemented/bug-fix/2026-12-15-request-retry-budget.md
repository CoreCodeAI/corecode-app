# Agent Note: Bound channel attempts across auto groups

Status: implemented

## Problem

A group change resets the priority index. A request could therefore consume multiple group budgets, and channel errors have a separate retry exception.

## Decision

RELAY_MAX_ATTEMPTS caps the recorded channel trail in both relay and task submission retry decisions. The first channel and repeated attempts on a channel each consume a slot. A nonpositive value keeps the existing policy.

## Alternatives considered

Using the priority index as the request budget would reset it when switching groups. Reinterpreting RetryTimes would change existing cross-group policies.

## Consequences

Operators can select a limit from observed recovery and latency. The limit bounds app channel attempts. It cannot count account switches internal to another service.

## Verification

Ran controller and service retry, task, group and channel tests. With a cap of two, a returning 503 went from five attempts to two. Tested the channel-error exception with and without the cap.
