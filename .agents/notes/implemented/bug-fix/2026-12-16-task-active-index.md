# Agent Note: Index unfinished PostgreSQL tasks in polling order

Status: implemented

## Problem

A poll or timeout sweep may read most completed tasks before finding a small set of active rows.

## Decision

Build partial indexes on id and submit_time after the main task table migration. Use PostgreSQL concurrent creation so the serving color can continue writing. Check validity because IF NOT EXISTS skips the invalid index left by an interrupted build.

## Alternatives considered

A status index does not provide either requested order across the set of unfinished states. A regular blocking build holds back writes while scanning the table.

## Consequences

The initial upgrade scans the table and may wait for old transactions. An invalid index stops migration with its name for manual repair. SQLite and MySQL use their existing indexes. No log database schema changes are required.

## Verification

Exercise InitDB twice on both empty and seeded databases for SQLite, MySQL and PostgreSQL. Check retained tasks, indexes and timeout cutoffs. Explain both polling queries on a mostly completed PostgreSQL table.
