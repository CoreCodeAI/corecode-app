# Agent Note: Collect Anthropic API key tunnel accounts into the pool snapshot

Status: implemented

## Problem

The pool tab (`site-insights?tab=pool`) showed zero accounts. Every account in the relay's
Sub2API is a cc-bridge tunnel (`t1`–`t5.aarrp.com`) — an Anthropic **API key** account (base
URL + key) — and the collector accepted only `anthropic` oauth/setup-token and `openai`
oauth. Two gates kept them out: this filter, and the scoped quota key's rule
(`account_types: [oauth, setup-token]`, widened in Sub2API's console on 2026-12-11).

## Decision

- **Collect `anthropic` `apikey` accounts.** Sub2API probes their `/usage` (the probe shipped
  the same day), so tunnels report 5-hour and 7-day windows like OAuth accounts. An official
  Anthropic API key account without a base URL returns an empty UsageInfo: it appears in the
  pool with no windows, which is the honest reading, not a failure.
- **`openai` apikey stays out** until such accounts report windows; adding them is the same
  one-condition change.
- **No frontend change.** The tab draws snapshot accounts per platform: the name
  ("t1.aarrp.com 中转"), the group badge ("aarrp-tunnel"), status badges and the window cells
  are all data-driven.

## Rollout

Ship the app server, then widen the scoped key's rule in the Sub2API console
(`corecode-quota-insights`: add `apikey` to its `account_types`). The pool tab fills within
one collection cycle (5 minutes).

## Verification

`TestSub2APIQuotaCollectsAnthropicAPIKeyAccounts` covers the new condition: an apikey tunnel
account is collected with its window, oauth and setup-token accounts stay collected, and an
openai apikey account stays out. `go test ./service -run Sub2API -count=1` passes.