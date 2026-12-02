# Agent Note: Record a channel payout made outside new-api

Status: implemented

## Problem

A withdrawal starts only when a channel requests one
(`POST /api/affiliate/self/withdrawals`); an administrator can then pay or
reject it. When the owner pays a channel by hand first, nothing records it:
the commission stays in the balance, so the console shows it as still owed,
and a later request would claim it again. On 2026-12-02 user 4470 was paid
¥75 this way while the balance held 37,502,986 quota (¥75.00).

## Decision

- **Root records the payout as a paid withdrawal.**
  `POST /api/affiliate/admin/users/:id/withdrawals` takes `quota`, `account`,
  `note` and `paid_at` (default now, never in the future).
  `model.RecordPaidAffiliateWithdrawal` takes the quota out of the balance and
  stores the withdrawal as `paid` in one transaction, with `created_at` and
  `processed_at` both `paid_at` and `processed_by` the administrator. The
  balance condition (`balance >= quota`) refuses more than the balance holds.
- **The administrator names the quota.** The balance keeps growing while
  invitees consume, so the record takes the amount actually paid and leaves
  later commission in the balance.
- **The same rules as a request, less the minimum.** Only channels qualify.
  The minimum withdrawal bounds what a channel may ask for, not what was paid,
  so it does not apply. The account may be empty, since the payee's account
  may not be on file.
- **The same guard as paying a pending withdrawal.** Root, `billing:write` for
  a personal access token, and a `user.manage` audit entry with action
  `record_affiliate_withdrawal`. It needs no step-up proof: like paying, it
  only takes quota out of a balance and credits no one.

## Alternatives considered

- **Write the row and the balance by SQL on production.** Rejected: a write to
  production goes through a reviewed change, and SQL leaves no audit entry.
- **Ask the channel to request a withdrawal, then pay it.** Rejected: it needs
  the channel to act for money already paid, and a request for the whole
  balance would include commission not yet paid.

## Trade-offs

- The console has no control for it yet; a script calls it with a root
  session or personal access token.
