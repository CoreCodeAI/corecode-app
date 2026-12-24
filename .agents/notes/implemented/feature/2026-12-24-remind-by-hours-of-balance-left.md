# Agent Note: Remind heavy customers by the hours their balance will last

Status: implemented

## Problem

The low-balance reminder fires when a charge takes the balance below `QuotaRemindThreshold`, 1000
quota units ($0.002) by default. A customer spending hundreds of dollars a day hears when requests
are already being refused. A fixed amount cannot fit both that customer and one who spends a dollar.

The check also compares the balance each request started with. With many requests in flight, the
balance can pass the threshold without any single charge crossing it.

## Decision

`service/balance_reminder_task.go` looks every five minutes on the master node:

- **Who:** enabled customers whose wallet pays at least $20 a day. Staff are left out.
- **Daily spend** is the larger of the last 24 hours and the 7-day average, so a burst counts at
  once and a quiet day does not hide the usual use. It comes from `quota_data`, which is current to
  within minutes, scaled by the wallet's share in `insight_user_hours`, which leaves out what plans
  paid but runs hours behind.
- **When:** under 24 hours left, and again under 3. Each level is sent at most once in 24 hours.
- **How:** through the customer's own notification channel and language, with the balance, the daily
  spend and the top-up link.
- **The customer's settings win.** With reminders switched off, or an own threshold set, this task
  sends nothing. The site switch `QuotaRemindEnabled` turns it off for everyone.
- **State** is one `balance_reminders` row per customer. A level rises through a conditional update,
  so the two servers of a release send one notice, and a failed send gives the claim back.
- **The first look only stores the level**, so a release does not mail everyone already low.

The fixed threshold stays as it is.

## Alternatives considered

- **Raise `QuotaRemindThreshold`.** One amount for every customer: $100 is an hour for some and a
  year for others.
- **Compute the line inside the charge path.** It adds a lookup to each request and keeps the missed
  crossing described above.
- **Use `insight_user_hours` alone.** Its latest hour was more than three hours old when checked, so
  a customer who sped up would hear late.

## Consequences

- A site with data export off has no `quota_data`, so nobody is reminded by time left.
- A customer whose top-ups never last a day gets the 3-hour notice, once a day.

## Verification

- `TestBalanceReminderFollowsHoursLeft`, `TestBalanceReminderLeavesOthersAlone` and
  `TestBalanceReminderClaim` send through a real webhook. Twelve rules were broken one at a time, and
  a test failed for each.
