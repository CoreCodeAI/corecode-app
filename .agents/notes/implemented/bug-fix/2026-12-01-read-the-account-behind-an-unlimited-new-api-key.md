# Agent Note: Read the account behind an unlimited New API key

Status: implemented

## Problem

On 2026-12-01 the site insights upstream tab showed the `usdj.zzshu.cc` account holding $99,999,999.95. The tab takes an account's balance from the freshest read among the channels on its host. Channels #7, #13 and #18 carry `"balance_source":"newapi"` ([why](../feature/2026-11-23-read-a-new-api-account-balance-on-an-openai-channel.md)) and read $132.80. Channels #19 (DeepSeek), #20 (GLM) and #21 (Gemini-Ultra) were created after that note without the key. Each one read `/v1/dashboard/billing/subscription`, which a new-api upstream answers with `hard_limit_usd: 100000000` for a key without a quota of its own (`controller/billing.go`), and stored about $99,999,9xx. #21 was read last, so its figure won.

The operator step in the earlier note had to be repeated for every new channel on that upstream, and it was missed three times.

## Decision

The OpenAI subscription read in `updateStandardChannelBalance` treats `hard_limit_usd == 100000000` as new-api's unlimited-key placeholder and reads the key's owner account through `updateChannelNewAPIBalance`, the same query `balance_source: newapi` selects. A channel on such an upstream needs no setting.

- The value is new-api's own constant; OpenAI and other subscription upstreams report a real limit, and a limited new-api key reports its quota, so neither takes the new path.
- When the upstream sends no `user_quota`, `updateChannelNewAPIBalance` returns its "unlimited quota" message and writes nothing, rather than storing the placeholder.
- `balance_source` stays: it skips the subscription request and serves channel types without a subscription read.

## Verification

`go test ./controller/ -run 'NewAPI|Sub2API|Balance'`. New test: an OpenAI channel without a source whose subscription reports 100000000 reads `/api/usage/token/` and `/api/status` after it and stores the account quota. The test that an ordinary subscription limit keeps the subscription read still passes.
