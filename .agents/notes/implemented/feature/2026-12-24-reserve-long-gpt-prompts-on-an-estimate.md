# Agent Note: Reserve quota for long GPT prompts on an estimate

Status: implemented

## Problem

A GPT request waits for tiktoken to count its whole prompt before the quota is reserved and a
channel is chosen. Claude requests use a weighted estimate and do not wait. Over 24 hours in
production, `pre_channel_ms.billing_estimate` had a p95 of 153 ms for GPT bodies under 1 MB and
310 ms at 1–4 MB, against 7–32 ms for Claude.

The count also settles requests whose upstream reported no usage, mostly ones the client left:
about 2,100 GPT requests in 7 days. The estimate is within 2% of tiktoken on source code, but
10% low on Chinese prose and 21% low on a Russian locale file, so those charges must stay exact.

## Decision

- **Reserve on the estimate, settle on the count.** Above 16 KB of prompt text,
  `EstimateRequestToken` returns the weighted estimate and counts the text in the background.
  `RelayInfo.GetEstimatePromptTokens` waits for that count, so every charge and every usage
  report built from it is what tiktoken gives.
- **Short prompts and other models are unchanged.** At 16 KB the count takes about 1 ms.
  `messages/count_tokens` still answers with the exact count.
- **A count that panics leaves the estimate**, and never blocks the request.

## Alternatives considered

- **Use the estimate for GPT everywhere.** It would change what customers pay when they stop a
  request early.
- **Turn off `CountToken`.** The reservation would ignore the prompt, and a user with little
  balance could overdraw by a whole request.

## Consequences

A reservation for a long GPT prompt can differ from the settled charge by the estimate's error.
Settlement already corrects that difference for every request. The CPU work is the same; it no
longer delays the upstream call.

## Verification

- `BenchmarkEstimateRequestToken`, 1 MB prompt: 65.4 ms before the reservation with the exact
  count, 1.1 ms with the estimate.
- `TestEstimateRequestTokenChargesLongGPTPromptsOnTheExactCount` compares the settled value with
  `tokenkit.Count`; the other tests cover short prompts, other model families, waiting and a panic.
- After release, compare the p95 of `pre_channel_ms.billing_estimate` for GPT with the figures above.
