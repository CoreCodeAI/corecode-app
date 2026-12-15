# Agent Note: Keep polling records distinct across channels and accounts

Status: implemented

## Problem

A platform-wide map keyed by upstream ID lost earlier rows when two channels or credential accounts issued the same task number. Polling could submit the wrong row to a channel.

## Decision

Index the dispatch map by the local primary key. Adaptors read the upstream number from each task. Match batch replies by upstream ID within the submitting channel and account.

## Alternatives considered

A channel prefix alone still collides across accounts on that channel.

## Consequences

This preserves polling for legacy tasks that use the public ID as a fallback. Upstream IDs still have to identify a single task within one credential account on one channel.

## Verification

Run TestRunTaskPollingOnceSeparatesReusedUpstreamIDs. The base sent two batches and left two tasks pending. The new path updates all three rows in separate batches on SQLite, MySQL and PostgreSQL.
