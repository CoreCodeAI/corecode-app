# Agent Note: Hide payment and invitations from users whose inviter manages their funds

Status: implemented

## Problem

A channel (user 6077) funds the users it invites itself. Those users should open the wallet and see their balance, what they have spent, their request count and their credit history, but no way to pay: no top-up methods, redemption code, plans, invitation commission or invitation summary.

## Decision

`affiliate_setting.managed_wallet_inviters` lists inviter user ids, one per line or comma separated. The self DTO (`buildSelfUserData`) carries `managed_wallet`: true when the user's `inviter_id` is listed. The console reads it:

- The wallet keeps the balance card, the payment-pending banner, the plan-gate notice and the recent credits, and drops the concurrency tier card, the top-up and redemption card, the plans card and the invitation commission card.
- The sidebar drops Invitations.
- The setting is a textarea on the invitation program page (`/affiliates`); the server rejects anything but positive ids.

The flag hides; it does not forbid. Top-up, subscription, redemption and affiliate APIs still accept these users, as the owner chose. The billing history dialog stays reachable, since it lists orders and credits.

## Alternatives considered

**A switch per affiliate row.** It needs a column, a migration and an admin control in the affiliate table for what is one channel today; the list moves to a column later without changing the DTO.

**Hard-coding the inviter.** The next channel would need a release.

**Refusing the payment APIs too.** The owner asked only to hide them.

## Verification

`setting/operation_setting/affiliate_setting_test.go` covers matching and validation. `web/src/hooks/__tests__/sidebar-config.test.tsx` fails on the old sidebar and passes once a managed user loses Invitations. First-load against main on the same machine: about 60 bytes more on each core page. The masked `index.js` is identical to main's, so the entry's growth is the new locale chunks' hashes; the sidebar condition costs 25 bytes in a shared chunk. Main's CI left `/dashboard/overview` 96 bytes.
