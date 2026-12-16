# Agent Note: Bound channel attempts across auto groups

Status: implemented

## Problem

A group change resets the priority index. A request could therefore consume multiple group budgets, and channel errors have a separate retry exception.

## Decision

Store `RelayMaxAttempts` in the request policy options. Each request takes its limit from the validated snapshot when routing starts. Both relay and task submission count the first channel and every subsequent attempt, including retries on the same channel. Zero keeps the existing retry rules. The console offers the control only when the server exposes the option.

## Alternatives considered

The priority index resets when switching groups. Changing `RetryTimes` would alter existing policies. A process environment variable would bypass the console and require a restart.

## Consequences

Operators can tune the limit after observing recovery and latency. New requests pick up the policy as each instance reloads its options. Account switches within another service have a separate budget.

## Verification

Exercise option persistence, rejected writes and reloads on SQLite, MySQL and PostgreSQL. A persistent 503 with four retries and a cap of two should stop after two attempts. Check the channel-error exception with and without the cap and save the limit through the console against both policy response shapes.
