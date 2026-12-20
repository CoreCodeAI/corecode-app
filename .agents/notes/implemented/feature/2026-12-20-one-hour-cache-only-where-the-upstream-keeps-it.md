# Agent Note: Ask for a 1-hour cache only where the upstream keeps one

Status: implemented

## Problem

The relay gives the bare cache breakpoints of a streamed Claude request one
hour ([2026-11-14 note](2026-11-14-default-claude-cache-breakpoints-to-one-hour.md)),
which costs 2x input on the write against 1.25x, and pays for itself only
when the entry survives a pause.

Most of the Claude channels do not keep it. The 吱吱鼠 channels bill the
1-hour write price and still drop the entry after 5 minutes, so the premium
buys nothing: the customer pays 1.6x the 5-minute write for a cache that
expires just as soon.

Which upstreams those are is not predictable from how they are sourced. The
self-hosted pool reaches Anthropic directly and honours the hour; ai369 (#67)
resells and honours it too, confirmed by the operator's own test on
2026-12-20; the 吱吱鼠 channels resell and do not. Only a test settles it.

In the 24 hours to 2026-12-20, 1-hour writes on #41, #26 and #49 carried
**$677 of premium over the 5-minute price** — $659 of it on #41 alone —
against $367 on #35, where the hour is real. That $677 is what this change
gives back to customers.

Two sources feed those writes, in roughly equal measure. 13,101 requests were
the relay's own default (`admin_info.default_cache_ttl` is `1h`); another
6,310, worth 99.5M write tokens, carry no such mark and come from clients
that set `CLAUDE_CODE_PROMPT_CACHE_TTL=1h` themselves — per user it is all or
nothing, the signature of a setting rather than a prompt shape. Leaving the
client's choice alone would therefore have left nearly half the overcharge in
place, which is why this rule overrides it.

The group is not the place to decide this. `Claude 满血自建号池（仅限 CC）`
carries #35, #67, #26 and #41 at once, so a request in that group may be
served by an upstream that keeps the hour or one that fakes it.

## Decision

- **A channel setting, `prompt_cache_ttl_1h`, says the upstream keeps the
  hour.** It is `ChannelOtherSettings` (the `settings` column), default off,
  and only an Anthropic channel (type 14) shows or stores it. Off is the safe
  default: a new or unknown upstream is not sent a breakpoint it would bill by
  the hour.
- **The 1-hour default applies only on a marked channel.** Everything else
  about that rule is unchanged: streamed requests, the estimate threshold, the
  bare-breakpoints-only condition, the `extended-cache-ttl-2025-04-11` beta,
  and the resend when an upstream rejects the rewrite.
- **Every other Anthropic channel is held to 5 minutes, overriding the
  client.** `relaycommon.PinPromptCacheTTL` lowers a breakpoint that names a
  longer ttl to `"5m"`. A client asking for an hour from an upstream that
  gives five minutes would pay the hour's write price for a five-minute entry,
  so the relay asks for what the upstream actually keeps. This is the one
  place the relay overrides the client's ttl rather than filling a default;
  the two rules never run on the same request.
- **A bare breakpoint is left exactly as sent.** Bare already means 5 minutes,
  and it is what Claude Code sends, so the ordinary request keeps its bytes
  and its prompt prefix from turn to turn. Writing an explicit `"5m"` into
  every body would have changed the prefix of every request on these channels
  for no gain. Only a value replacement is written, in place, at the offset
  gjson reports; an offset that does not match, or a result that is not valid
  JSON, leaves the body as sent.
- **Non-streamed requests are pinned too.** The 1-hour default skips them
  because an auto mode check's cache write is never read back, but an explicit
  1h there is still billed at the 1-hour price, so lowering it is worth doing.
- **Billing is not special-cased.** The customer is charged from the usage the
  upstream reports for the request that was sent. Asking for 5 minutes is what
  makes the upstream report, and bill, a 5-minute write. An upstream that
  reports a 1-hour write for a body that asked for 5 minutes is overcharging
  on its own terms, and shows up as a `pinned_5m` request with
  `cache_creation_tokens_1h` in the log.
- **Both rules share the kill switch.** `claude.default_prompt_cache_ttl` set
  to `off` or empty stops the relay touching a ttl at all, in either
  direction.
- **Logged per request:** `admin_info.default_cache_ttl` gains `pinned_5m`,
  set only when a client's longer ttl was actually lowered. A body already
  meaning 5 minutes logs nothing, as before.

## Alternatives rejected

- **Decide by group name.** One group spans upstreams that keep the hour and
  upstreams that fake it, so it would keep sending the hour to the latter, and
  a group rename would silently change billing.
- **Write an explicit `"5m"` into bare breakpoints,** to stop an upstream
  applying a 1-hour default of its own. No upstream does. Non-streamed
  requests are the control: the 1-hour rule skips them, so their breakpoints
  reach the upstream bare. On #41 in the last day, every such user's writes
  came back `5m` and none came back `1h`. Writing the field anyway would have
  changed the prompt prefix of every request on three busy channels to defend
  against a case the logs rule out.
- **Charge the 5-minute price whatever the upstream reports.** It hides an
  upstream overcharging us instead of surfacing it, and the per-request log
  above makes the mismatch visible for a supplier conversation.

## Rollout and rollback

An unmarked channel is pinned to 5 minutes, so the two channels that keep the
hour are marked before the release rather than after: the running server has
no `prompt_cache_ttl_1h` field and does not re-serialise `settings`, so the
value is stored and ignored until the release reads it. CoreCode marked #35
(`Sub2api Claude 自建号池`) and #67 (ai369) on 2026-12-20. Marking after the
release instead costs those pools a window of 5-minute caching; it fails
nothing either way.

Watch `admin_info.default_cache_ttl` (`1h` on the marked channels, `pinned_5m`
where a client asked for an hour), the split between
`cache_creation_tokens_1h` and `cache_creation_tokens_5m` per channel, and the
cache read share, which should not fall: the entries still live 5 minutes, as
they did in fact before.

Rollback, fastest first: mark the channels back as 1h (no release); set
`claude.default_prompt_cache_ttl` to `off` to stop every rewrite; roll the
image back only if the server itself misbehaves.

## Tests

- `relay/common/prompt_cache_ttl_test.go`:
  `TestPinPromptCacheTTLLowersEveryBreakpointTheClientChose` puts a client
  `1h`, an explicit `5m` and a bare breakpoint in one Claude Code body, with a
  further `1h` inside a tool's input, and pins it: the two long ones are
  lowered where they stood, the bare one and the tool input are untouched, and
  every other byte matches.
  `TestPinPromptCacheTTLLeavesABodyThatAlreadyMeansTheTTL` fixes that the
  ordinary body, an all-`5m` body, bodies without breakpoints and invalid JSON
  come back unchanged, with `changed` false.
- `relay/claude_handler_test.go`
  `TestClaudeHelperKeepsOtherChannelsAtFiveMinutes`: through `ClaudeHelper`,
  an unmarked channel sends bare breakpoints untouched, lowers a client's `1h`
  to `5m` and logs `pinned_5m`, does the same on a non-stream request, and
  never adds the beta; a marked channel keeps the client's hour and fills bare
  breakpoints as before; `off` leaves the hour alone. Forcing the channel
  marked fails three of the seven cases, and removing the pinning block fails
  the two lowering cases.
- The three existing cache-ttl handler tests now mark their channel as a real
  1-hour upstream, which is what they were always testing.
- `web/src/features/channels/lib/__tests__/prompt-cache-ttl-channel-setting.test.ts`:
  the switch defaults off, saves and reads back on an Anthropic channel, and
  is dropped from the settings of a channel of another type.
