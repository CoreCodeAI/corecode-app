# Agent Note: Show possible key accounts the account manager's WeChat QR code once

Status: implemented

The cross-repository decision is `corecode-infra`
`notes/workspace/implemented/feature/2026-12-08-copy-possible-key-accounts-to-a-feishu-base.md`:
which columns the app owns, the Feishu app and Base, and the order of release. This note is the
app's side, as built.

## Problem

A customer who pays a large top-up or files an invoice application is likely to spend more, and
the operator wants an account manager to reach them. The console has to ask each such customer
once, with the account manager's WeChat QR code and a field for their own WeChat ID, without
getting in the way: the prompt closes, and closing it ends it. The sales team works from a Feishu
Base, so the answers must reach it.

## Decision

- **A `crm_leads` row per customer** (`model/crm_lead.go`, unique `user_id`). It records the
  source (`topup` or `invoice`), its reference (trade number or invoice id), the CNY amount,
  when the prompt was shown, and the WeChat ID. `RecordCrmLead` inserts with `ON CONFLICT
  (user_id) DO NOTHING`, so the first trigger wins and a second, or a second server, changes
  nothing. It runs after the payment or application has committed and only logs a failure: a
  lead never fails a payment.
- **The triggers.** `NoteCrmTopUp` runs after `completeOnlineTopUp` (Stripe, epay, NOWPayments,
  Dodo), `ManualCompleteTopUp` and `CreditChainDeposit`. Their `Money` is the CNY the customer
  paid (`getPayMoney`, `chainDepositPrice`), compared with `crm_lead_setting.topup_min_money`
  (default 300, inclusive) after rounding to fen. Offline and offline-backfill top-ups and
  balance purchases are skipped by provider. Creem and Waffo are not hooked: their `Money` is
  not guaranteed to be CNY, and CoreCode does not use them. `SubmitInvoice` records the
  customer's own application; `CreateInvoiceAdmin` does not.
- **No backfill.** Customers who qualified before the release are asked only when they next do
  one of these things; an earlier invoice application does not stop a new one from counting.
- **Shown once, closed or answered.** `GET /api/user/crm-prompt` answers `pending` (a lead not yet
  shown, while the switch is on) or `done`. The console reports `POST /api/user/crm-prompt/shown`
  as soon as it opens the dialog; the update is conditional on `prompted_time = 0`, so two tabs
  are harmless. `POST /api/user/crm-prompt/wechat` stores the ID and marks the prompt shown if no
  report came first. The ID must match `^[A-Za-z0-9_\-+.@]{2,64}$`: a WeChat ID, a phone number or
  a QQ email, which also keeps formulas and markup out of the Base. All three routes are
  session-only (`accessTokenSessionRule`); the WeChat route has the user critical rate limit.
- **The console prompt** (`features/crm-prompt`) is lazy-loaded from `AuthenticatedLayout`, as
  `TermsConsentPrompt` is. It asks once per visit (`staleTime` five minutes) and remembers in
  `localStorage` (`corecode_crm_prompt_done:<user id>`) that the prompt is over, so a customer
  who was asked stops asking the server. A confirmed payment (`usePaymentConfirmation`, which
  covers payments in another tab and chain deposits) and a submitted invoice application send a
  `corecode:crm-prompt-check` window event, so a customer who becomes a lead during a visit sees
  the prompt then. An event keeps those flows free of the prompt's query and its provider.
  Payments that return to the console by redirect are asked on load. The QR code is
  `web/public/account-manager-qr.jpg`, 480 px wide, 70 KB, shown at 240 px.
- **The Feishu sync** (`service/crm_lead_sync.go`) is the system task `crm_lead_sync`, every
  minute while the app ID, secret, Base token and table ID are set; the runner gives one pass at
  a time across both release colors. Every change raises `revision`; a pass copies up to 50 rows
  whose `revision > synced_revision` and then sets `synced_revision` with `WHERE synced_revision
  < revision`, so a change made during the pass is copied on the next one. It writes only the
  server's columns; the tag 潜在大客户 only when it creates a record. A record someone deleted
  (`1254043`) is created again. A failure leaves the row queued with `sync_error` and drops the
  cached tenant token. The URL column takes `{link, text}`, linking to the admin users page
  filtered by username.
- **Settings** are `crm_lead_setting.*` options (`setting/operation_setting/crm_lead_setting.go`),
  set through `PUT /api/option/`; `feishu_app_secret` ends in `secret`, so `GET /api/option/`
  hides it. `topup_min_money` must be positive. There is no settings page: the copy would load on
  every core page, and the operator sets these once.

## Alternatives considered

**Show the prompt from `GET /api/user/self`.** Fewer requests, but the self payload is cached and
read everywhere; a separate route keeps the prompt's state out of it and lets the console stop
asking once the prompt is over.

**Poll for the prompt.** A minute's poll on every console page for every customer, almost all of
whom never become leads. The check event and the load-time read cover every way a customer
becomes one.

**A lease of the sync's own.** The system task runner already gives one pass at a time. A crash
between creating a Feishu record and storing its id can still leave one duplicate record, which
the team can delete; nothing is lost.

## Consequences

- `crm_leads` is new; `AutoMigrate` creates it. No existing table changes.
- Seven new console strings are in the core locale part, because the prompt is reachable from the
  layout: `/dashboard/overview` and `/keys` grow by 195 bytes each (531 and 654 bytes left
  locally against `web/first-load-budget.json`; main had 726 and 849).
- One extra small request per console visit until the prompt is over for that customer.
- With `crm_lead_setting.enabled` off (the default), nothing is recorded and no prompt is shown;
  leads already recorded still sync.

## Verification

- `go test ./model/ -run 'TestCrmLead|TestCrmPrompt'` on SQLite 3.50.4, MySQL 5.7.44 and
  PostgreSQL 16.15: thresholds (¥299.99 no, ¥300 yes), first trigger wins, admin-completed and
  on-chain top-ups count, offline, backfill, balance and unpaid ones do not, nothing while off;
  shown once, a second report harmless, a WeChat ID without a report ends the prompt, revisions,
  a stale sync mark cannot roll back.
- `go test ./service/ -run TestCrmLeadSync` against a stubbed Feishu: create with the tag, no
  write for an unchanged lead, update without the tag or any team column, deleted record created
  again, failure kept queued with its error, token reused.
- Mutations caught on their assertions: a strict `>` threshold, the hook removed from
  `completeOnlineTopUp`, the tag sent on update.
- `src/features/crm-prompt/__tests__/crm-prompt.test.tsx`: shown once and reported, closing
  ends it without another read, an invalid ID refused in place and a valid one sent trimmed,
  a check event shows the prompt to a new lead, a prompt the server ended is never shown.
