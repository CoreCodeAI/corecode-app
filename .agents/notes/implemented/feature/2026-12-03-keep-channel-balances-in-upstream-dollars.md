# Agent Note: Keep channel balances in the upstream's dollars

Status: implemented

## Problem

Site insights show a channel's balance times its `credit_price` ([why](2026-12-03-show-upstream-balances-in-dollars-paid.md)), and the channel list was changed to match it. For derouter (#11, price 0.7003) the column then read $1,013.75, which is what a top-up there cost, not what the balance is worth: the setting records a top-up bonus, while `relaykit/dto/channel_settings.go` leaves "the channel's own balance in the upstream's dollars". An owner reading the channel list wants the amount still spendable, and multiplying it by the bonus rate makes every reader divide it back.

## Decision

The balance column formats the stored balance as it is: derouter's $1,447.60 of list price, the same figure its own dashboard and the balance API report. The tooltip gives what that balance cost, `Paid $1,013.75, at $0.7003 per upstream dollar`, and the toast after a balance query reports the upstream amount too. A channel without `credit_price` reads the same either way.

The stored `balance` and the balance API are unchanged, so auto-ban still compares the upstream's own number with 0. Site insights keep showing dollars paid, where the question is what the rail costs rather than what is left in it. A balance the upstream reports in another currency, unlimited, or as limits is shown as reported.

## Verification

`bunx vitest run src/features/channels/components/__tests__/channel-balance-cell.test.tsx` covers a priced channel showing $285.60 with "Paid $199.92, at $0.70 per upstream dollar" on hover and an unconverted query toast, beside the existing currency, unlimited and limit cases. `bun check -b` for the types and `bun run format:check` for the formatting.
