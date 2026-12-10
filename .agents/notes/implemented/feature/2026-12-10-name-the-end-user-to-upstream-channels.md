# Agent Note: Name the end user to upstream channels

Status: implemented

## Problem

CoreCode serves many customers through one key per upstream channel. The upstream sees one
key and cannot tell them apart, so it spreads a customer's requests over its account pool:
each move rewrites the prompt cache at full price, and one customer's refusals count against
every account. CoreCode's own customers have the same problem one level down, when one
CoreCode key serves many people.

The upstream contract is in `corecode-infra`'s
`notes/workspace/implemented/architecture/2026-12-10-send-an-end-user-header-to-upstream-channels.md`.

## Decision

- **Customers may name an end user.** `X-End-User`, `^[A-Za-z0-9_.:-]{1,128}$`, on every
  `/v1` route (`service.ClientEndUser`). An invalid value counts as absent, with no error.
- **The upstream gets CoreCode's id, never the customer's value.**
  `service.UpstreamEndUser` is `u_` and 16 hex digits of an HMAC under `CRYPTO_SECRET`
  over the account id and, if named, the customer's end user. A request that names none is
  its account's own end user, so every request to a channel that takes the header carries
  one and the upstream's anonymous path is never shared by two accounts.
- **Per channel, opt-in.** `other_settings.end_user_header` names the header the upstream
  reads (`X-End-User`, or a vendor's own name); empty sends none.
  `ValidateEndUserHeader` refuses credential, hop-by-hop and content headers. The value is
  set after passthrough rules and header overrides, so neither can replace it.
- **The customer's header never leaves.** `x-end-user` is in
  `passthroughSkipHeaderNamesLower`, so a `*` or regex passthrough rule does not forward it.
- **Our own stickiness follows the end user.** The last-channel fallback key gains
  `:eu:<sha1 prefix>` when the request names an end user, so two people on one key keep
  separate channels. Rule pins (Claude Code's session, Codex's `prompt_cache_key`) are
  unchanged: they are already finer than the end user.
- **Logs.** The customer's end user is a public `other.end_user`, so they can reconcile by
  user. `admin_info` carries `upstream_end_user` and the upstream's `X-Sticky-Status` and
  `X-Sticky-Account`, kept only when they are short tokens.

## Alternatives considered

- **Forward the customer's header.** One customer could then send another's id upstream and
  share an account binding with them, and the value may carry personal data.
- **Put the id in `metadata.user_id`.** Claude Code keys its session there, the client
  check reads it, and changing the body breaks the cache the change is meant to keep.
- **Turn the header on for every channel.** Upstreams that do not strip it would forward it
  to Anthropic or OpenAI.

## Rollout

Server first; no channel sends anything until an operator sets `end_user_header` on it,
which today means editing the channel's `settings` JSON through the admin API (the console
form keeps unknown keys on save). Set it only on an upstream that has confirmed it strips
the header. Customers can send `X-End-User` from the release on; until a channel takes it,
it changes only the fallback key and the log.

## Verification

- `TestEndUserHeaderSendsCoreCodesID`: the upstream header is `UpstreamEndUser`, not the
  customer's value, under a vendor name too, and a channel override cannot replace it.
- `TestEndUserHeaderIsNotPassedThrough`: `*` and `re:(?i)^x-` rules forward `X-App` and not
  `X-End-User`.
- `TestUpstreamEndUser`: stable per pair, distinct across end users and accounts, an invalid
  value counts as absent.
- `TestLastChannelIsKeptPerEndUser`: two end users on one token keep channels 26 and 27; a
  request naming none finds neither. With the key suffix removed it fails on 27.
- `go test ./service/ ./relay/channel/... ./model/` pass.
