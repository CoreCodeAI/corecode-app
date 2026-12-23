# Agent Note: Issue Stripe invoices on demand

Status: implemented

## Problem

The Receipt button in billing history opens Stripe's receipt, which proves a
payment but carries no invoice number, buyer name, address or tax ID. A
customer reported on 2026-12-22 that it is not a standard invoice PDF. The
invoice center does not help: it issues Chinese VAT invoices.

## Decision

- **An Invoice button on each paid Stripe top-up.** It opens a form for the
  buyer's name, address and tax ID, and then offers the PDF. The owner chose
  issuing on demand on 2026-12-23, over an invoice for every payment.
- **The payment that settled the order settles the invoice.**
  `POST /api/user/topup/invoice` opens a draft, adds one line for what Stripe
  collected, finalizes it, and calls `attach_payment` with the order's
  succeeded PaymentIntent. Stripe marks the invoice paid without a charge, so
  orders older than this change can have one. The SDK has no method for that
  call; it goes through the SDK's backend.
- **Stripe is the record.** The invoice carries `metadata.trade_no` and is
  found by listing the customer's invoices, so there is no new column. Links
  expire, so `GET /api/user/topup/invoice` reads a fresh one each time. When
  there is no invoice yet, it answers the buyer of the customer's latest one
  to fill the form.
- **An attempt resumes where the last one stopped.** The invoice's status says
  what is left to do, and the draft and its line carry idempotency keys, so two
  requests at once produce one invoice. The slower one may answer an error;
  asking again returns the invoice.
- **One order, one kind of invoice.** The order is claimed in `invoice_items`
  with `invoice_id` 0, under the unique `claim_key` applications use, so the
  invoice center stops offering it, also on an older server during a release.
  A refusal from Stripe to open the draft releases the claim. A timeout or
  server error keeps it, because the invoice may exist.
- **English, A4, with the payment written on it.** The document follows the
  Stripe customer's `preferred_locales`, set to `en`. The PDF keeps saying
  "amount due" after payment, so a header field and the footer say when it was
  paid.
- **Owner or administrator only**, with the same answer for every order that
  cannot have one, as for receipts. A refunded payment gets no new invoice. A
  personal access token needs `wallet:read` or `wallet:write`.

## Alternatives considered

- **Checkout's `invoice_creation`.** Costs 0.4% of every payment (up to US$2),
  leaves out past orders, and must collect the buyer before payment.
- **Render the PDF ourselves.** No fee, but it needs its own numbering, storage
  and layout.

## Trade-offs

- **The live key `corecode-live-newapi` needs Invoices: Write** before release.
  Without it the button answers "Failed to load the invoice". A restricted test
  key with that, Charges and Refunds: Read, Customers: Write and Checkout
  Sessions: Write completed the flow.
- Stripe lists 0.4% per paid invoice for Invoicing. Its documentation does not
  say whether an invoice settled by an attached payment is charged, and test
  mode showed no such fee. Check the first live invoice.
- A paid invoice cannot be edited or voided, so the form says to check the
  details first.
- Issuing writes the buyer's name, address and language to the Stripe
  customer.
- The seller's name and address come from the Stripe account's public
  details.
- Plan orders have no button, as they have no receipt button.

## Verification

- `TestTopUpInvoiceIsIssuedOncePerOrder` runs against a stub Stripe API: no
  write for a stranger, an incomplete buyer, a refunded payment or an order an
  application holds; the claim released on a refusal and kept on a server
  error; a half-finished invoice continued without a second line.
- Against Stripe test mode and PostgreSQL 18.6 on 2026-12-23: a paid HK$116.89
  Checkout was invoiced from the console, and two simultaneous requests with a
  restricted key produced one paid invoice with one line. The tests use
  SQLite. MySQL was not run; the schema is unchanged.
