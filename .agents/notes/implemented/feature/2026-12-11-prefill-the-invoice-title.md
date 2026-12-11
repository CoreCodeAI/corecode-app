# Agent Note: Prefill an invoice application with the last title

Status: implemented, pending merge

## Problem

Every application asked for the title, the taxpayer number, the category and the email
from scratch. A customer who invoices every month typed the same company and 18-character
number each time. An administrator filing for a customer on `/invoice-management` had to
find them in an earlier application or ask the customer again.

## Decision

- **The last title comes from the applications already stored.**
  `model.LastInvoiceTitle` reads the title type, title, tax number, category and email of
  the account's latest application whose status is not `rejected`. A rejection usually
  means the title was wrong, so it is not offered again. No table or column is added.
- **Both forms receive it with data they already load.** `GET /api/invoice/summary` adds
  `last_title` for the customer's form; `GET /api/invoice/admin/orders` adds it for the
  account the administrator looked up. Either is `null` before the first application.
  An administrator's filing and a customer's own application feed the same value, so
  each side sees what the other entered last.
- **The form fills once, and never over typing.** The summary can arrive after the form
  mounts. `InvoiceForm` resets to the last title the first time one arrives, and only if
  the form is untouched. A stored category the administrator has since removed falls
  back to the first category offered. A stored email wins over the account's email.
- The server change is additive. The console released before it ignores the field; the
  console released after it reads `null` from an old server as "no title".

## Alternatives considered

- **Save the title in the browser.** Needs no server change, but an administrator's
  browser would hold every customer's titles, and a customer on another device starts
  empty.
- **A saved-titles table the customer manages.** Supports several companies per account,
  but adds a settings page for a case no customer has asked for. The latest application
  covers the repeat case.

## Verification

- `go test ./controller -run TestInvoice` on SQLite and PostgreSQL 18.6:
  `last_title` is `null` before the first application, equals the filed title on both
  routes afterwards, is `null` for another account, and is `null` again once that
  application is rejected. Dropping the status filter fails the test. MySQL was not run.
- Vitest: the form opens with the last title and submits it unchanged; a title that
  arrives after mount fills an untouched form and leaves typed text alone. Dropping the
  dirty check fails the second test.
- `bun run typecheck`, `bun run lint:check`, `bun run build` and `bun run first-load:check`
  (`/keys` 241 bytes left). No string was added.
