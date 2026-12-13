# Agent Note: Block a lenient conversation only on a quick second refusal

Status: implemented

## Problem

The [violation guard](../feature/2026-10-25-violation-guard.md) holds a conversation the
upstream refuses for a lenient category: an unchanged resend is stopped, and the customer
can go on. When the upstream refused that conversation a second time, the guard blocked it.
The block keys on the refused message's position, and every later turn of a Claude Code
session carries that message, so the rest of the session was stopped. The customer had to
`/rewind` or start over.

On 2026-12-13 `frontier_llm` refusals rose to 26 a day from 9 customers, against 0 to 12 a
day before, across three unrelated upstreams (channels 35, 46 and 47). The refused text was
ordinary: video motion work, legal pages, file reorganising, "继续", and Claude Code's own
prompt-suggestion request. User 13 had refusals in one Claude Code session 36, 23 and 15
minutes apart. Each second refusal blocked the session: 30 requests were stopped between
23:26 and 00:32 CST. An operator lifted the user twice. The account was never suspended,
and the customer read the blocks as a ban.

## Decision

- **A further lenient refusal blocks the conversation only within
  `lenientBlockSeconds` (10 minutes) of the conversation's last refusal.** A customer who
  rewords the refused ask is refused again within that time, and is stopped as before.
- **A later lenient refusal holds the conversation again.** `RecordUpstreamRefusal` records
  it under its own conversation key, so its unchanged resend is stopped, and the customer
  continues past it. The earlier refused conversation goes in the transient
  `ViolationRecord.HeldConversationKey` (`gorm:"-"`), and `applyViolationStrike` checks
  repetition against it. The refusal merges into the earlier incident, as before, and
  adds no warning or strike.
- **Unchanged:** strict categories block at the first refusal; client checks and
  uncounted-model refusals are held as before; warnings, strikes, suspensions and the ban
  review count the same. The loader still blocks a conversation key recorded twice, and only
  a quick refusal now produces one.
- The console help for `lenient_categories` says "refuses it again within ten minutes", in
  all eight locales. The key is in the `rest` locale part, outside the first-load budget.

## Verification

- New subtest `a lenient refusal long after the last one holds the conversation instead of
  blocking it` in `TestViolationStrikePolicy`. It drives `RecordUpstreamRefusal`, ages the
  first refusal by 15 minutes in `violation_records` and `user_violation_states`, and
  checks: the second refusal is `merged` under its own key; the session continues before
  and after it; its unchanged resend is stopped; all of this survives a reload; and a third
  refusal within ten minutes blocks.
- The subtest fails on `origin/main`'s `service/violation_guard.go`, where the second
  refusal is stored under the first key and blocks. It also fails with each of three
  mutants: `HeldConversationKey` ignored (the refusal warns or suspends instead of merging),
  `lenientBlockSeconds` 0, and `lenientBlockSeconds` 30 days. Before
  `user_violation_states.last_strike_at` was aged too, the first mutant passed through the
  strike merge window.
- `go test -race -p 1 ./service/ -run 'TestViolation|TestRiskGate'` passes, and so do
  `go test ./model/ ./setting/...` and `go vet` of the three packages. The strike policy test
  passes on SQLite and on PostgreSQL 16 (a local container). MySQL was not run; no query or
  schema changed.
- Console: `bun run lint:check`, `bun run format:check`, `bun run build` and
  `bun run first-load:check` pass. `/keys` has 74 bytes left, and the reworded key does not
  load there.
