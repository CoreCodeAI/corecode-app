# Agent Note: Keep polling records distinct across channels and accounts

Status: implemented

## Problem

A platform-wide map keyed by upstream ID lost earlier rows when two channels or credential accounts issued the same task number. Polling could submit the wrong row to a channel.

## Decision

Index the dispatch map by the local primary key. Adaptors read the upstream number from each task. Match batch replies by upstream ID within the submitting channel and account.

## Alternatives considered

A channel prefix alone still collides across accounts on that channel.

## Consequences

This preserves polling for legacy tasks that use the public ID as a fallback. New asynchronous submissions reserve a unique digest of channel, length-prefixed account and upstream ID in the task INSERT. An insert conflict takes the existing failed-insert refund path before a response is sent. Inline terminal results and missing IDs have no claim. A completed async task keeps its claim for the lifetime of its row. Existing rows keep NULL, so operators must reconcile pre-upgrade collisions separately and drain older writers before relying on this constraint.

On an existing large PostgreSQL installation run `bin/postgres_task_identity.sql` before rollout to build the unique index outside startup. Verify the index is valid before starting new writers. Fresh databases use the schema migration.

## Verification

Run TestRunTaskPollingOnceSeparatesReusedUpstreamIDs. The base sent two batches and left two tasks pending. The new path updates all three rows in separate batches on SQLite, MySQL and PostgreSQL.
