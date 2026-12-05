# Recharge a per-request task whose pre-charge had been refunded

## What changed

`settleTaskBillingOnComplete` in `service/task_polling.go` no longer leaves a
per-request task at zero. When `BillingContext.PerCallBilling` is set, the task
settles as `SUCCESS`, and `task.Quota` is `0`, the settlement charges the
per-request price again through `RecalculateTaskQuota`. The price comes from the
submit-time snapshot (`ModelPrice × QuotaPerUnit × GroupRatio`, the same formula
`calculateAudioQuota` uses to pre-charge), computed by the new
`perCallTaskQuota` in `service/task_billing.go`. A missing or non-positive price
leaves the task free, and a saturated conversion carries its `QuotaClamp` into
the settlement.

`POST /api/task/recharge` (`controller/task.go`, admin only, scope `ops:write`)
charges a named set of settled tasks the same way, for tasks that have to be
corrected without another poll. It refuses any task that is not `SUCCESS` or
whose quota is not zero.

## Why

A refund zeros `task.Quota`; a per-request model has no usage expression, so
nothing recomputes it when the result arrives later. On 2026-12-05, 57
`seedance-2.5-720p-fixed` tasks were refunded by the poll failure described in
[the adjacent note](2026-12-05-auth-failures-must-not-count-toward-poll-giveup.md).
Requeueing them brought back 57 delivered results at `quota = 0` — $501.60
billed to nobody. The per-second task in the same batch self-corrected, because
its tiered snapshot settles on completion.

The gap was not specific to that incident: every path that refunds early and
finishes late hits it — the timeout sweep, a manual requeue, a re-poll after a
transient upstream error.

## Alternatives considered

- **Charge inside the requeue endpoint**: requeue runs before the upstream
  reports a result, so it would bill tasks that never deliver. It also leaves
  the timeout-sweep path uncovered.
- **Correct these 57 tasks by hand**: leaves the next incident to be found by
  reading task rows.

## Verification

- `go test ./service/ -run TestSettle_PerCallBilling`: a refunded per-request
  result is charged 4,400,000 quota with a consume log; a refunded failure and a
  task with no recorded price both stay free.
- After the deploy, `POST /api/task/recharge` with the 57 task ids returned
  `charged: 57`. The tasks moved from `quota = 0` to `4400000` each, users' rows
  gained 57 consume logs of 4,400,000, and the payer's balance fell by
  250,800,000.
