# Agent Note: Show a customer only the attempt that ended the request

Status: implemented

## Problem

A retry writes one error log per failed attempt, and the customer's log page reads the same
table the operator's does. A request that recovered on a second channel therefore showed
the customer a red error row with the failing upstream's status, even though the answer
arrived: the customer's caller saw `200`, the console showed `502`. The retry work of
2026-12-10 made this common by retrying every channel in a tier.

## Decision

- **An attempt the request retried past is marked `admin_only`.** `logs` gains a
  `admin_only` boolean (`model.Log.AdminOnly`); `RecordRelayErrorLog` and
  `ProcessChannelError` take the flag, and each relay retry loop passes
  `decision.Action == "retry"`. The attempt that ends the request — success is not logged,
  a stop is — stays visible to its owner.
- **User-scoped queries filter it out.** `GetUserLogs`, `StreamUserLogs`,
  `GetLogByTokenId` and `SumUsedQuota` add `admin_only = false`; `GetAllLogs`, which backs
  the operator's log page, is unfiltered, so the trail of attempts remains available for
  diagnosis.
- **The column is additive.** GORM's `AutoMigrate` adds it to the relational table; the
  ClickHouse schema gains the same column and a startup `ALTER TABLE ... IF NOT EXISTS` for
  tables created before it. Older rows default to `false`, which is what they were: every
  pre-existing error row is a row the customer saw.
- **Errors that never reached a channel stay visible.** Request-plugin ingress errors and
  no-channel errors pass `false`: they are the customer's own outcome, not an attempt the
  request recovered from.

## Alternatives considered

- **Write only the final outcome row.** The operator loses the record of which channels the
  request tried and why each failed, which is the signal that diagnosed the retry behavior
  in the first place.
- **Filter in the console.** The API stays a leak: a customer reads `/api/log/self` directly.

## Verification

- `TestRetriedAttemptErrorLogsStayAdminOnly`: a retried attempt and a final attempt on the
  same request count as 1 for `GetUserLogs` and 2 for `GetAllLogs`, and no billing quota is
  affected.
- `TestProcessChannelErrorUsesSnapshotWithoutLeakingChannelMetadata`: the final attempt is
  still visible to its owner.
- `go test ./model/ ./service/ ./controller/ ./setting/operation_setting/ ./relay/` pass;
  the only failure, `TestUpstreamAddressesMaskOnlyConfiguredAddresses/environment_proxy_...`,
  fails identically on `origin/main` in this environment.
