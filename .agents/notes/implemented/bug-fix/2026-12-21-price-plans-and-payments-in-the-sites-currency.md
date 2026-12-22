# Agent Note: Price plans and payments in the site's currency

Status: implemented

## Problem

The wallet printed what a customer pays with a hardcoded yuan sign. On Iskra, which charges
rubles, the on-chain top-up quote, the top-up history and the plan prices read as yuan, and
Google Analytics received ruble amounts labelled CNY.

A plan paid from the balance cost `price_amount × QuotaPerUnit`, which is right only where one
unit of credit costs one unit of the payment currency. corecode.live sells credit at ¥1 a unit,
so it held there. Iskra sells a unit for ₽82: its ₽299 plan would have cost ₽24,518 of balance.

## Decision

- `sitePaymentCurrency()` answers rubles when `PriceBoardCurrencies` offers RUB, the rule the
  price board's `priceBase` already uses, and yuan otherwise. The payment formatters and the
  analytics purchase event read it.
- A plan's balance cost divides by `Price`, as a top-up's credit does, in
  `calcSubscriptionBalanceQuota` and in the purchase dialog.

corecode.live lists no currencies and has `Price` 1, so neither its text nor its charges change.

## Alternatives considered

- **A payment-currency option.** It would have to agree with `PriceBoardCurrencies` and `Price`,
  and nothing would check that it did.
- **Keep plan prices in credit units on Iskra.** The charge would be right and the price shown
  would read ₽3.65 for a ₽299 plan.

## Consequences

Iskra's existing plan holds a dollar price, so its `price_amount` is converted to rubles at
cutover. The staff pages under site insights still explain themselves in yuan.
