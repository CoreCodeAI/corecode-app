# Agent Note: Credit only Stripe sessions this server opened

Status: implemented

## Problem

The Stripe webhook found the order to credit by `client_reference_id` and did
not compare the amount paid. A webhook signature proves the event came from
our Stripe account, not that this server opened the session: whoever pays
through a Payment Link or a pricing table sets `client_reference_id` in the
URL. With either on the account, a customer could open a large order, pay a
small link naming it, and be credited in full. Upstream fixed the same flaw in
new-api v1.0.0-rc.53 (`e9f1bef02`).

## Decision

Every Checkout Session carries the order number in its metadata, which only
our API key can write. The webhook acts on an order only when that value
equals `client_reference_id`; otherwise it logs an error and leaves the order
alone. The refund lookup applies the same rule.

Sessions without the metadata are accepted when Stripe created them before
2026-12-24 00:00 UTC and not through a Payment Link, so a checkout page open
during the release is still credited. The date is a constant, not the release
time: delayed payments can arrive days later. A release after that date would
have to move it.

## Alternatives considered

- **Upstream's patch.** It drops `client_reference_id` and derives the order
  number from a hash of the session id. An order opened before the release
  would be paid and never credited, and the receipt and refund lookups, which
  this fork added, find sessions by `client_reference_id`.
- **Compare the amount.** Promotion codes and dashboard Prices make a
  legitimate payment differ from the order's price.

## Consequences

A Payment Link on this Stripe account can no longer settle an order. Money
paid that way stays in Stripe and shows as an error in the log.

## Verification

`controller/topup_stripe_test.go` covers bound, unbound, replaced and earlier
sessions, and the webhook flow end to end with bound sessions.
