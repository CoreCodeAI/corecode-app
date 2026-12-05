# Auth failures must not count toward the poll-giveup counter

## What changed

`recordPollFailure` in `service/task_polling.go` no longer increments
`PrivateData.PollFailures` when the failure class is `pollClassAuth` (HTTP 401
or 403). The consecutive-failure cutoff (`TASK_POLL_MAX_FAILURES`) now applies
only to genuinely unrecognized or transient upstream responses; auth failures
are exempt.

A matching admin endpoint `POST /api/task/requeue` (`controller/task.go`,
registered in `router/api-router.go`) resets selected FAILURE tasks back to
IN_PROGRESS, clearing `PollFailures`, so the polling loop re-polls and settles
billing naturally.

## Why

On 2026-12-05 between 01:51 and 02:23 (Beijing time), sub.zzshu.cc returned
HTTP 403 to every task-status poll on channel 9 (Seedance video). Because
every 403 counted toward the consecutive-failure threshold, the poller failed
and fully refunded all 60 tasks that were in-flight during that window — 58 of
which the upstream later completed successfully. The result was $520.80 of
incorrectly refunded charges (57 fixed-price × $8.8 + 1 per-second × $19.20).

A 403 is a channel-wide condition: the upstream rejects every query while the
auth credential is invalid or rate-limited. No individual task caused it, so no
individual task should be penalised. The timeout sweep (`TASK_TIMEOUT_MINUTES`,
now 720 minutes) remains the only backstop for tasks that genuinely cannot be
polled.

## Alternatives considered

- **Raise `TASK_POLL_MAX_FAILURES`**: only delays the same outcome; a 2-hour
  auth outage still exceeds any reasonable threshold.
- **Separate auth-failure counter with its own threshold**: adds complexity
  with no benefit; the timeout sweep already bounds the worst case.

## Deployment note

Deploy the new image, then call `POST /api/task/requeue` with the task IDs left
`FAILURE` by the 2026-12-05 incident. The poller re-queries each task and
settles the ones that deliver.

Requeue alone does not restore a per-request charge: that settlement is
described in
[the recharge note](2026-12-05-recharge-per-request-tasks-after-a-wrong-refund.md).
Until that change is deployed, call `POST /api/task/recharge` after the
requeued tasks have settled.
