# Agent Note: Suspend at the second strike, and answer a rejection with 400

Status: implemented

## Problem

On 2026-12-12 user 657 was suspended for three hours by refusals of Claude Code's own auto
mode checks ([lenient empty category](2026-12-12-judge-uncategorized-refusals-as-lenient.md)).
That fixed the category. Three further problems showed in the same incident:

- **One strike suspended the whole account.** `applyViolationStrike` suspended at the first
  strike of a non-lenient category. Every session of the customer stopped for
  `suspend_hours` (3 in production), although the upstream had refused one conversation.
- **Claude Code showed the suspension as a bad API key.** The guard answered every rejection
  with 403. Claude Code renders a 403 as "Credentials rejected / Your model provider
  rejected your API key" and hides the message, so the customer saw an authentication
  failure, not the suspension and its end time.
- **The relay never saw a suspension or a lift made by the other color.** The in-memory
  state loaded once per process. During a blue/green release, strikes and lifts written by
  the draining color reached only the database.

The refusals came from `t1`–`t5.aarrp.com`, which run cc-bridge. cc-bridge 0.11.1 dropped
`stop_details` on every path; 0.11.2 passes them on
([joe-alphafox/cc-bridge#16](https://github.com/joe-alphafox/cc-bridge/pull/16)).

## Decision

- **`violation_guard_setting.suspend_strikes`, default 2.** A strike suspends once the
  customer's strikes in the window reach it; an earlier strike blocks (or, for a lenient
  category, holds) its conversation only. 0 and 1 suspend at the first strike, the old
  behavior. Reaching `ban_strikes` by a lenient category still suspends, whatever this is.
- **A strike that suspends no one merges for ten minutes only.** The merge window was
  `suspend_hours`, which assumed the strike suspended. A customer still sending would have
  had every refusal of the next three hours merged into the first strike. Like a warning,
  the strike now shortens the merge to `minViolationMergeSeconds`: the retries of its own
  incident merge, a later refusal is the next strike.
- **Operators are told of such a strike** when `suspend_hours` is not 0, titled
  "已记违规并锁定该会话，未暂停（第 N 次起暂停）". An alert prints an empty category as
  "（未分类）".
- **Every guard rejection is a 400.** Suspended, conversation blocked, unchanged resend,
  client-check limit and model-refusal limit. The error codes and messages are unchanged;
  the error type was already `invalid_request_error`.
- **The state is read again every ten minutes.** A strike or a lift counts a generation; a
  read that a change overlapped is not installed, so it cannot replace the newer copy. A
  failed reload keeps serving what was loaded.
- The console gains "Violations before suspending" and rewords the suspension-hours help, in
  all eight locales.

## Alternatives considered

- **Keep the first-strike suspension and rely on the lenient categories.** Production lists
  three of them, but any other category still stopped every session at once, and about 14 of
  the 21 restrictions reviewed in late November looked like false positives
  ([lenient bans](../feature/2026-11-27-leave-the-ban-of-lenient-refusals-to-operators.md)).
- **Count only by conversation and never suspend.** A customer opening new conversations the
  upstream refuses costs the pool account a refusal each time; the second strike still
  suspends them.
- **429 instead of 400.** Claude Code retries a 429, so a suspended client would keep
  sending until the suspension ended.

## Consequences

- Production has no `suspend_strikes` row, so the release applies the default 2: the next
  non-lenient first strike blocks its conversation instead of suspending. Rollback is one
  option write, `violation_guard_setting.suspend_strikes=1`.
- With production's `ban_strikes` 3, a non-lenient customer is struck, suspended, then
  disabled; the third strike disables as before.
- Each first strike posts a Feishu alert that did not exist before.
- A client that treated 403 as "stop using this key" now sees a 400 with the same code.

## Verification

- `TestViolationStrikePolicy` gains three cases: the first strike blocks only its conversation
  and alerts, a retry five minutes later merges, a refusal fifteen minutes later suspends and
  the next disables; `suspend_strikes` 0 suspends at once; a stale state is read again, and a
  read overlapped by a strike is not installed. The status assertions now expect 400.
- Mutations, each failing its case with the package compiling: first strike suspends; strike
  keeps the long merge; never reload; generation ignored; 403 restored; no strike alert.
- Passes on SQLite and PostgreSQL 18.6. MySQL was not run: no MySQL server or working Docker
  was available locally, and CI sets no `TEST_MYSQL_DSN`.
- Console: `bun run typecheck`, `format:check`, `lint:check`, and `first-load:check` after
  `bun run build` (`/keys` 278 bytes under its budget).
