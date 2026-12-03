# Agent Note: Show upstream balances in dollars paid

Status: implemented

## Problem

Some upstreams grant a bonus on top-up: derouter.ai gave $285.60 of credits for $200 on 2026-12-02. Their balance API answers in those credits, so the upstream cards on site insights showed $444.79 for derouter when the money behind it was about $311.50, and the account's worth could not be compared with the others.

## Decision

A channel setting `credit_price` says what one dollar of the upstream's balance cost, in US dollars: 0.7003 for derouter (200 / 285.6). It is optional; 0 or absent means a dollar, and a negative value is rejected on save.

- Site insights multiply by it. The upstream channel card's balance and the runway account's balance, spending and daily bars are in dollars paid, so the days left are unchanged. Both rows carry `credit_price`, and the balance hint shows the credits behind the figure when the price is not 1.
- The channel's stored `balance` stays in the upstream's credits. Auto-ban compares it with 0 and the channel list shows what the upstream reports, so neither changes.
- The upstream bill feeding the margin is not converted. derouter reads no bill, and for an upstream that does, its cost in credits times the price is a separate change to the margin figures.

## Operator step

Add `"credit_price":0.7003` to channel #11's `settings` through `PUT /api/channel` with `{id, type, settings}`, keeping its other keys. Update it when a top-up grants a different bonus.

## Verification

`go test ./model/ -run 'UpstreamRunway'` covers a priced channel's balance and spending scaled with days left unchanged, beside an unpriced channel left alone. `GOWORK=off go test ./dto/` in `relaykit`, and `bun check -b` with the site-insights tests in `web`.
