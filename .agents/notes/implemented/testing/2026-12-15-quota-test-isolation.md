# Agent Note: Run the quota audit test independently

Status: implemented

## Problem

Running the quota audit test on its own returned 401 before the handler ran. It depended on another test having initialized a legacy transition date.

## Decision

Use the same local scoped fixture as the audit tests with the scope already required by the route.

## Alternatives considered

Setting a global transition date changes state for subsequent tests.

## Consequences

The test still checks success and rejection paths and both operation and request audit entries.

## Verification

Run TestManageUserQuotaMiddlewareKeepsOneOperationPerRequest alone on SQLite, MySQL and PostgreSQL and with the controller quota tests.
