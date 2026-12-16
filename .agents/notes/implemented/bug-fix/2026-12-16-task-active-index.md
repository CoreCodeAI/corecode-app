# Agent Note: Index unfinished PostgreSQL tasks in polling order

Status: implemented

## Problem

A poll or timeout sweep may read most completed tasks before finding a small set of active rows.

## Decision

Run `bin/postgres_open_tasks.sql` once against an existing application database before rollout. Fresh installations run it after their first schema migration. Startup only checks the catalog and logs missing or invalid indexes. Use PostgreSQL concurrent creation so the serving color can continue writing. Check validity because IF NOT EXISTS skips the invalid index left by an interrupted build.

## Alternatives considered

A status index does not provide either requested order across the set of unfinished states. A regular blocking build holds back writes while scanning the table.

## Consequences

The initial upgrade scans the table and may wait for old transactions. An invalid index stops the standalone script with its name for manual repair. Until the script succeeds, polling can use the existing slower plans. SQLite and MySQL use their existing indexes. No log database schema changes are required.

## Verification

Exercise the standalone script twice on PostgreSQL. Check retained tasks, indexes and timeout cutoffs. Explain both polling queries on a mostly completed PostgreSQL table.
