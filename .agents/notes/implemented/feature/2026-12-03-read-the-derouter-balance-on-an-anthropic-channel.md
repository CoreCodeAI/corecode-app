# Agent Note: Read the derouter.ai account balance on an Anthropic channel

Status: implemented

## Problem

Channel #11 "Derouter" is an Anthropic channel (type 14) on `https://api-direct.derouter.ai/proxy`. Its balance query is the Anthropic one, which asks `{base}/v1/pool/balance` for a gpt-load pool; derouter has no such path, so the channel list and the upstream cards on site insights showed no balance. derouter reports the account balance on its management API, `GET https://cf-api.derouter.ai/balance`, a different host from the one models are called through. It answers only an account key, with decimal strings: `{"balance":"100.0000","locked_balance":"20.0000","available":"80.0000"}`.

## Decision

`balance_source` takes a third value, `"derouter"`, routed in `updateStandardChannelBalance` like `"sub2api"` and `"newapi"`.

- The query goes to the fixed management URL, not the channel's base URL, with the channel key as a bearer token. Channel #11 holds the account's only key, the account key, so no second key is stored.
- The stored balance is `available`: `balance` less the cost derouter holds for requests in flight. It is in derouter's USD credits, which a top-up grants with a bonus ($200 bought $285.60 on 2026-12-02), so a credit costs less than a dollar.
- A refused key, a missing `available` or a value that is not a number is an error and writes nothing, as for the other sources. A balance of 0 or less disables a channel with auto-ban on.

## Operator step

Add `"balance_source":"derouter"` to channel #11's `settings` through `PUT /api/channel` with `{id, settings}`, keeping its other keys, then `GET /api/channel/update_balance/11`.

## Verification

`go test ./controller/ -run 'Derouter|BalanceSource'` and `GOWORK=off go test ./dto/` in `relaykit`. The tests cover the documented answer stored as `available`, and a refused key, a missing field and a non-number leaving the stored balance and status alone.
