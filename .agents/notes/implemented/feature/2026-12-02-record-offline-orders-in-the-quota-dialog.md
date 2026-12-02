# Agent Note: Record an offline order from the adjust-quota dialog

Status: implemented

## Problem

An enterprise customer pays by bank transfer and is promised a contract bonus,
such as PathPal's 10% (user 3163). The console had no control for
`POST /api/user/topup/offline`
([why it started script-only](2026-11-17-record-offline-payments.md)). So an
operator added the quota by hand in the adjust-quota dialog, working out the
bonus themselves, and then had someone run a script to record a backfill order
for it. For PathPal that happened five times between 2026-11-12 and 12-02
(orders 2039, 2063, 2590, 3270, 3997). Each time the two steps had to agree on
the amount, the bonus and the time, and on 11-12 the credit was $400 too high.

## Decision

- **A fourth mode, offline order, beside add, subtract and override.** The
  administrator enters one figure, the money received in CNY. The dialog shows
  the user's contract rate (`GET /api/user/:id/contract-bonus`) and asks
  `GET /api/user/topup/offline/quote` for the bonus. It then lists the amount
  bought, the bonus at the rate applied, and the credited total. The rate
  applied is the contract rate or the site's tier for the amount, whichever is
  higher, and a line says so when the site's tier wins.
- **The quote is the bonus sent.** Confirm stays disabled until a quote for
  the amount now typed has arrived, so a stale quote never sets the bonus.
- **Credit, not backfill.** The order is sent with `backfill: false`, so one
  step credits `amount + bonus` and records the revenue. Backfilling quota
  already added by hand stays with the script.
- **The money received sets the amount bought.** The amount is the money
  divided by the site's top-up price (`price` from `/api/status`, yuan per
  quota dollar, 1 on 2026-12-02), rounded down to whole dollars, because the
  endpoint takes whole quota dollars. The dialog first had a separate amount
  field and an optional money field for a negotiated price. The owner chose
  one field on 12-02: 14 of the 15 offline orders before this change had equal
  money and amount, and two figures were read as a question to answer each
  time. A payment at a negotiated price goes through the script.
- **Same step-up as the script.** The dialog asks for an
  `admin.user.topup.offline` proof bound to the exact payment and sends the
  same fields with it. `paid_at` is set one minute in the past, because the
  server refuses a time ahead of its clock and the proof binds whatever time
  the dialog sends.
- **Admin-only calls stay off the core pages.** The quote and record calls live
  in `features/users/offline-topup-api.ts`, not `features/users/api.ts`, which
  `/keys` loads. All 15 new locale keys fall in the `rest` part.

## Alternatives considered

- **Show the bonus in the add mode.** Rejected: an add writes
  `user.quota_add` and no order, so the money would still not count as revenue,
  and the gifted share in the funds view would grow.
- **Work out the bonus in the console from the contract rate.** Rejected: the
  server applies the higher of the contract rate and the site's tier, and its
  quote is what the record endpoint is meant to receive.
- **A paid-at picker.** Left out: every recording so far happened the day the
  money arrived. A payment recorded late still goes through the script with an
  explicit `paid_at`.

## Trade-offs

- A fraction of a dollar the money buys is dropped from the amount but stays
  in the revenue: at `price` 1, ¥5000.50 buys $5000 and records ¥5000.50.
- The field is labelled CNY. A payment in another currency would need a label
  or a field of its own.

## Verification

- `user-quota-dialog.test.tsx`: in offline mode the dialog shows a 10% contract
  rate, and for ¥5000 at `price` 1 it shows a $500 bonus and $5,500 credited,
  with Record order disabled until the quote arrives. At `price` 2, ¥5000 buys
  $2,500 and credits $2,750; with the division by the price removed, that test
  fails. Recording sends `/api/verify` the
  context `{user_id, money: 5000, amount: 5000, bonus: 500, paid_at,
  backfill: false}` and posts the same body with the single-use proof. With
  `bonus` forced to 0 in the dialog, the second test fails.
- First-load: every core page keeps its file count. Merging the fields cost
  each core page 47 bytes against main built on the same machine, and the
  entry script is identical to main's with chunk hashes masked: the bytes are
  brotli on new chunk names.
