# Agent Note: Retry every channel in a priority tier before falling back

Status: implemented

## Problem

A priority tier acted as one attempt. `retry` indexed the sorted distinct priorities, so a
failed attempt jumped straight to the next tier and never tried another channel at the same
priority. A tier holding three supplier channels therefore offered one attempt, and with
automatic disabling off a dead top-tier channel kept taking first attempts. Gateway
timeouts (504, 524) were excluded from retries outright.

## Decision

- **The attempt index addresses a channel, not a tier.** The selector walks the candidate
  list priority by priority and counts each channel before descending, so attempts 0..n-1
  cover the top tier and then move on (`model/channel_cache.go`, `model/ability.go`).
- **A retry prefers a channel the request has not used.** The relay adds
  `FilterPreferUnusedChannel` with the ids already attempted (`service.AddUsedChannelPreference`,
  `AppendUsedChannel`'s trail). The selector filters the target tier by it and, when every
  channel in the tier is used, falls back to the whole tier, so a one-channel tier still
  retries its channel instead of skipping it.
- **No retry after the response started.** Once a byte has reached the client the relay loop
  stops with `response_already_started`; a second attempt would append a second answer.
- **504 and 524 retry.** Both are removed from `alwaysSkipRetryStatusCodes` and added to the
  default retry ranges. They arrive before a body; the written-response guard covers a
  timeout after the first bytes.

## Alternatives considered

- **Keep one attempt per tier and only add channels.** This cannot use a tier's second
  channel at all, which is the case the change exists for.
- **Exclude used channels as a hard filter.** A tier with one channel then returns no
  candidate and the request fails earlier than before, so the exclusion is a preference with
  a fallback.
- **Count errors per channel and disable after a threshold.** That is a new stateful
  mechanism; the existing package exposes only first-error disabling plus relay-watch's
  probe-based recovery, and the failover now routes around a failing channel without it.

## Rollout

Server only; no option changes required. `RetryTimes` remains the retry budget: with 3, a
request makes at most 4 attempts, so the lowest tier is reached only after the channels
above it are exhausted. Enabling `AutomaticDisableChannelEnabled` remains an operator choice;
relay-watch can auto-recover only type-1, single-key, unproxied channels, so channels it
cannot probe stay at `auto_ban = 0` unless someone accepts manual recovery.

## Verification

- `TestSelectionWalksEveryChannelInAPriorityTierBeforeFallingBack`: attempts 0 and 1 pick
  the two channels of the top tier, attempt 2 falls to the next tier.
- `TestSelectionFallsBackToAUsedChannelWhenItsTierHasNoOther`: a one-channel tier retries
  its channel instead of returning none.
- `TestSelectionPastTheLastTierStaysInTheLowestTier`, and the weight test, keep the
  existing lower-tier and weighted-random behavior.
- `TestDatabaseSelectionWalksEachChannelInAPriorityTier`: the database path (no memory
  cache) behaves the same.
- `TestGatewayTimeoutsAreRetryable`, `TestNoStatusCodeIsAlwaysSkipped`,
  `TestGatewayTimeoutRetriesAnotherChannel`: 504 and 524 retry.
- `go test ./model/ ./service/ ./controller/ ./setting/operation_setting/` pass. The one
  failure, `TestUpstreamAddressesMaskOnlyConfiguredAddresses/environment_proxy_...`, fails
  identically on `origin/main` in this environment.
