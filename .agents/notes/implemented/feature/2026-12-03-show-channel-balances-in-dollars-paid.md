# Agent Note: Show channel balances in dollars paid

Status: implemented

## Problem

Site insights show a channel's balance times its `credit_price` ([why](2026-12-03-show-upstream-balances-in-dollars-paid.md)), while the channel list showed the stored balance in the upstream's credits. For derouter (#11, price 0.7003) the two pages read $310 and $443 for the same account, and the owner asked for the channel list to match.

## Decision

The balance column multiplies the balance by `credit_price` before formatting, so it reads the same dollars paid as site insights. Its tooltip adds the upstream credits behind the figure and the price, with the string site insights already use, and the toast after a balance query is converted the same way. A channel without the setting is shown as before.

The stored `balance` and the balance API stay in the upstream's credits, so auto-ban still compares the upstream's own number with 0. A balance the upstream reports in another currency, unlimited, or as limits is shown as reported; the price applies only to the dollar amount.

## Verification

`bunx vitest run src/features/channels/components/__tests__/channel-balance-cell.test.tsx` covers a priced channel shown in dollars paid with its credits on hover and a converted query toast, beside the existing currency, unlimited and limit cases. `bun check -b` for the types.
