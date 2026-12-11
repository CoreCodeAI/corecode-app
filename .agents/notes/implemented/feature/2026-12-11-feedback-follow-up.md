# Agent Note: Let a customer add to a feedback report

Status: implemented

## Problem

A report carried one administrator reply and one description written at
submission. A customer who later found more detail — another request id, a
time the problem happened again — had no way to add it. Their only options
were a second report or a channel outside the console. Report #1077 asked for
a follow-up reply for exactly this reason.

## Decision

- **A report now has a conversation.** `feedback_replies` stores one row per
  message: `feedback_id`, `author_id`, `is_admin`, `content`, `created_time`.
  `GET /api/feedback/self` and `GET /api/feedback/admin` attach each report's
  messages, oldest first. `admin_reply` keeps holding the latest
  administrator message, so a console build that predates this release still
  shows it.
- **`POST /api/feedback/self/:id/replies`** takes `{content}` (trimmed, at most
  2000 characters) and appends it to a report the signed-in customer owns.
  Another account gets `Feedback not found`. A report allows at most 20
  customer messages; the 21st answers 429. A follow-up on a resolved or
  invalid report reopens it to `pending`, so it returns to the review queue.
- **A customer message never moves `replied_time`.** That pair of times
  counts only administrator changes, so the customer's own message cannot
  make the report look unread to them.
- **An administrator's changed reply joins the conversation.** Saving the
  status with a new `admin_reply` appends an admin message; saving the same
  text again does not post it twice. The dialog no longer prefills the reply
  box with the previous text — it shows the conversation above and an empty
  box for the next message.
- **The console shows the same conversation on both sides.** On `/feedback`
  each report lists the messages with You / Support team labels and an
  "Add information" form. On `/feedback-admin` the review dialog shows the
  same messages above the reply box. Reports created before this release have
  no messages and fall back to their single `admin_reply`, as before.

## Alternatives considered

- **Append to `description`.** No history, no author, and it would rewrite
  what the customer originally wrote.
- **One more text column for a single follow-up.** Cheaper, but the second
  follow-up would overwrite the first, and an administrator's later reply
  would still replace the earlier one.
- **A separate "reply" report in the same list.** Splits one problem across
  reports and loses the status, the reward and the attached context.

## Verification

- `go test ./controller -run TestFeedback` (SQLite): a follow-up is trimmed,
  stored with its author and listed back; another account cannot append; blank
  and oversized messages are rejected; an administrator's reply joins the
  conversation and saving it twice does not duplicate it; a follow-up on a
  resolved report reopens it and does not count as an unread reply; the 21st
  customer message answers 429.
- `vitest run src/features/feedback src/features/feedback-admin`: a report
  shows both sides of the conversation; Add information posts to
  `/api/feedback/self/3/replies` and reloads the list; the existing admin
  review flow still sends status, reply and reward.
- `bun run typecheck` and oxlint on the changed files.
