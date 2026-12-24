# Agent Note: Prompt heavy customers in the console before the balance runs out

Status: implemented

## Problem

The low-balance reminder fires when a charge takes the balance below `QuotaRemindThreshold`, 1000
quota units ($0.002) by default. A customer spending hundreds of dollars a day hears when requests
are already being refused. A fixed amount cannot fit both that customer and one who spends a dollar.

## Decision

`web/src/features/balance-prompt` shows a dialog on the console's signed-in pages, with the hours
left, the balance, the daily spend and a button to the wallet.

- **Who:** customers spending at least $20 a day. Staff and managed wallets are left out, and so is a
  customer who switched reminders off or set an own threshold.
- **Daily spend** is the largest of the 7-day average, yesterday and today so far, so a burst counts
  at once.
- **When:** under 24 hours left, and again under 3. Each level shows at most once in 24 hours. An
  urgent showing counts for the milder level too, so a small top-up does not bring a second dialog.
- **Balance** includes active plans. Nothing shows until the plans have loaded, or while a plan is
  unlimited.
- **It waits its turn:** it does not open on the wallet page or over another dialog.
- **State** is one `localStorage` entry per account. When storage is blocked, the times are kept for
  the visit.

It reads the queries the sidebar's balance already makes and adds no endpoint or table. The fixed
threshold and its notice stay as they are.

## Alternatives considered

- **Send it by email or the customer's notification channel.** The operator chose a dialog over more
  mail. It would also need a background task and a table to send each notice once.
- **Raise `QuotaRemindThreshold`.** One amount for every customer: $100 is an hour for some and a
  year for others.

## Consequences

- A customer who only uses an API client and never opens the console does not see it.
- Showings are remembered per browser, so a second browser can show the dialog again.
- A site with data export off has no daily spend, so nobody is prompted.

## Verification

- `web/src/features/balance-prompt/__tests__/balance-prompt.test.tsx` covers the levels, the repeat
  limit, blocked storage and who is left out. Rules were broken one at a time to confirm that a test
  fails for each.
- The production build ran against a mock API in Chrome at 1280, 375 and 320 px: the dialog fits,
  "Later" closes it, a reload does not bring it back, and "Add credits" opens the wallet.
