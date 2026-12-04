# Agent Note: Retry on a channel the request has not tried

Status: implemented

## Problem

On 2026-12-04 channel #25 (AiyunRouter) ran out of quota and answered every request with 403.
A customer reported a Claude Code session that never moved off a failing channel. The Claude
groups had four enabled channels: #11 Derouter, #23 吱吱鼠, #24 ArtAI and #25, at priority 5
for #11, #23 and #24, and 3 for #25 at the time.

A retry picked its channel by retry index: the first retry took the second-highest priority, the
second retry the third, and so on (`model.GetRandomSatisfiedChannel`). Channels sharing the failed
channel's priority were never tried, and once the priorities ran out every retry returned to the
lowest one. User 376's requests went `24 → 25 → 25` and `11 → 25 → 25`: ArtAI had no free account,
the retry skipped Derouter and 吱吱鼠, and Aiyun refused twice. A session bound to a channel under
`prefer` retried on the top priority at random, so it could land on the channel that just failed
it (`TestChannelAffinityRetryPriorities`, "affinity hit": `[27, 24, 27]`).

In the 24 hours to 09:00 on 12-04, the Claude channels logged about 3,800 failures that stopped
with `strict_session` without trying another channel, most of them ArtAI's "No available
accounts" 503 and Derouter's 429. `claude cli trace` has no session mode and the legacy
`skip_retry_on_failure`, which makes it strict: a request the rule matches never retries.

## Decision

- `service.CacheGetRandomSatisfiedChannel` first excludes every channel in the request's
  `use_channel` trail and takes the highest priority that still has a channel. Peers at the
  failed channel's priority come before a lower priority, and no channel is tried twice while
  another remains.
- Once every candidate has been tried, selection falls back to the walk by retry index, so a
  group with one channel still retries it. The upstream "no channel" exclusion
  (`2026-11-21-stop-retrying-an-upstream-that-has-no-channel.md`) applies in both passes.
- The HTTP relay, task submission and Responses WebSocket loops all record the trail and select
  through this function, so all three change. A task retry pinned to its origin channel uses
  `LockedChannel` and does not select.

## Alternatives considered

- **Exclude the failed channel for good.** The 11-21 note counted 59 requests in seven days
  that succeeded only on a retry to the channel that had just failed them, mostly pool channels
  that were the group's only channel. The fallback keeps those.
- **Fail over strict sessions on errors that mean the channel is dead.** It would need a
  classifier for every upstream's quota and key messages. Aiyun's 403 body is two concatenated
  JSON objects, so `RelayErrorHandler` reports only "bad response status code 403". Automatic
  channel disabling is off globally for the same reason the 11-21 note gives.
- **Keep sessions strict to protect thinking signatures.** In the same 24 hours, 70 Claude
  Code sessions succeeded on more than one of these channels, and one of them later logged an
  invalid thinking signature. Moving a session among these channels rarely breaks it, and a
  move costs one prompt-cache write on the new channel.

## Consequences

- A request whose channel fails retries on that channel's peers before a lower priority, and
  on lower priorities before repeating any channel.
- A session bound under `prefer` retries elsewhere when its channel fails. `SwitchOnSuccess`
  then rebinds it to the channel that served.
- Strict sessions still never retry. The live `claude cli trace` rule stays strict until an
  operator sets its `session_mode` to `prefer`; this change alone does not move the Claude Code
  sessions in the problem above.
- With every channel at one priority, a request can visit three channels where it used to
  visit two, so a widespread outage sends more attempts upstream.

## Verification

- `TestRetriesTryEveryChannelBeforeRepeatingOne` (`controller/upstream_no_channel_retry_test.go`)
  runs selection with and without the channel cache over two channels at priority 5 and one at
  3. Ten runs each check that the second attempt is the other priority-5 channel, that the third
  and fourth go to priority 3, and that a one-channel group retries its channel. On `main` the
  second attempt goes to priority 3 every time.
- `TestChannelAffinityRetryPriorities` now expects `[27, 24, 30]` for a bound `prefer` session
  with two retries, where `main` gives `[27, 24, 27]`. Both tests were run against the base
  commit in a detached worktree and fail there.
- With `web/dist/index.html` stubbed as CI does, `go vet ./...` and `go test ./...` pass in the
  root module. No other module changed.
