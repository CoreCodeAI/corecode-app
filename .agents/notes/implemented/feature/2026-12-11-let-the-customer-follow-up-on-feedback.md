# Agent Note: Let the customer follow up on a feedback report

Status: implemented, pending merge

## Problem

A report held one description and one administrator reply. A customer who wanted to
correct or add to a report, or answer the reply, had to file a new report. Feedback #140
(account 1077) asked for a way to continue the conversation, because a second report
loses the first one's context.

## Decision

- **A report carries a conversation.** `feedback_messages` stores each follow-up after
  the description and the first reply: the report, the author, whether an administrator
  wrote it, the text and the time. List responses and the admin `PATCH` response add
  `messages`, oldest first, read with one query per page. The author id is not sent.
- **`POST /api/feedback/self/:id/messages`** appends the customer's follow-up of up to
  2,000 characters to one of their own reports; another account's report answers
  "Feedback not found". A resolved or invalid report goes back to pending, so it counts
  in the admin sidebar badge again. A pending or in-progress report keeps its status.
  One account may add 10 follow-ups an hour, counted from the stored rows, and the route
  shares the feedback submit rate limit. Like the rest of `/api/feedback`, it accepts only
  a console session from a personal access token.
- **An administrator answers with `follow_up`** on the existing `PATCH`. A non-blank one
  is appended as an administrator message and moves `replied_time`, so the customer's
  unread reminder fires as it does for the first reply. `admin_reply` stays the first
  reply and can still be edited.
- **The console** shows the conversation under the first reply on `/feedback` and in the
  review dialog. Each report on `/feedback` has an "Add more information" button that
  opens a text box. The dialog offers "Add a new reply" once the report has a first
  reply. The first reply shows no time once a conversation exists, because
  `replied_time` moves with every later reply.
- The server change is additive. The console released before it would get 404 from the
  new route; the server ships first, as the release order requires.

## Alternatives considered

- **Append the follow-up to `description`.** Needs no table, but the administrator
  cannot tell what is new, and the customer's words and the reply interleave in one
  field.
- **Let a customer reopen by filing a new report that links the old one.** Keeps the
  model unchanged, but splits one case across rows and counts against the five reports an
  hour.
- **Move the first reply into `feedback_messages`.** Gives a uniform thread but needs a
  data migration and changes what the deployed console reads.

## Verification

- `go test ./controller -run Feedback` on SQLite: only the owner can follow up; blank
  and over-long text are rejected; a follow-up reopens a resolved report and leaves a
  processing one as it is; the administrator's `follow_up` is appended, keeps
  `admin_reply`, and moves `replied_time`; the eleventh follow-up in an hour gets 429. A
  second `AutoMigrate` finds nothing to change. MySQL and PostgreSQL were not run.
- `go test ./middleware ./router ./model`.
- Vitest: the conversation renders under the first reply; a follow-up posts trimmed text
  to its report and reloads the list; the dialog shows the conversation and sends
  `follow_up`; a report with no first reply offers no new-reply field.
- `bun run typecheck`, `bun run lint:check`, `bun run build` and `bun run first-load:check`.
  The five new strings partition to `rest`.
