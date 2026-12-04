# Agent Note: Capture every direct channel and attribute Claude sessions

Status: implemented, pending merge

## Problem

The direct-route capture added on 2026-11-28 selected channels by an explicit
allowlist (`session_capture_setting.channel_ids = [7,12,13,18,19,9]`). On
2026-12-04 the relay moved Claude traffic off the disabled `gpt-load-claude`
channel (ID 1) to direct Claude channels 11, 23, 24 and 25, which the allowlist
did not name. In the last hour before this change the engine saw zero Claude
requests; the direct channels carried every Claude request, and none of them
was copied newer than the switch. The allowlist is also the wrong shape: every
new direct channel silently starts outside the audit.

Even when a direct Claude request was copied, `pkg/sessioncapture` published
`session.source = "none"`, because unlike the engine it did not read the Claude
Code session UUID. The long-term exporter selects `claude_code_session` and
therefore could not assemble those events into a session, even though their
bodies held the identifier.

## Decision

- **Capture every channel except the relay's engine channels.** The setting
  becomes `exclude_channel_ids`; `BeginSessionCaptureAttempt` skips a channel
  whose `base_url` host is `gpt-load`, plus any explicitly excluded ID. The
  engine captures its own requests, so this keeps one producer per request and
  removes the need to update an allowlist when a direct channel is added.
- **Read the Claude Code session UUID from the request body.** The new parser in
  `pkg/sessioncapture/claude_session.go` mirrors the engine's
  `internal/dialect/claude_session.go`: `metadata.user_id` is either the legacy
  `user_<hex>_account_<uuid>_session_<uuid>` string or a JSON string with
  `session_id`. A header fallback reads `X-Claude-Code-Session-Id`. A valid UUID
  sets `session.key` and `session.source = "claude_code_session"`; otherwise the
  source stays `none`.
- **Allowlist only the audit headers.** `x-claude-code-session-id` joins the
  existing header allowlist; credentials stay out.
- **Keep the wire envelope unchanged.** Ingest already accepts a
  `claude_code_session` source from either producer, so this is an app-only
  change. The existing `session_capture_setting.channel_ids` row is left in
  place but ignored.

## Alternatives considered

- **Add the four channel IDs to the existing allowlist.** It fixes today's
  outage but repeats the failure the next time a channel is added. The engine
  host check is stable and already identifies the two channels the app must not
  duplicate.
- **Drop the engine exclusion and deduplicate at ingest.** Both producers use
  different request IDs for the same request, so the catalog would count it
  twice; excluding the engine at the source is simpler than teaching ingest to
  pair two producers.
- **Parse the session only from the header.** Some clients send the UUID in
  `metadata.user_id` and not in a header; the engine already treats the body as
  authoritative.
- **Backfill old `none` events in this change.** Their request bodies are
  stored, but re-deriving the key requires a catalog rewrite and a second
  ingest pass. This change stops new loss; the backfill is separate work.

## Consequences

- A direct request is copied once even when the customer's traffic later moves
  between direct channels and the engine; the shared Claude session UUID keeps
  the assembled session intact.
- `session_capture_setting.channel_ids` no longer controls capture. An operator
  who needs to exclude a channel sets `exclude_channel_ids` instead.
- The new-api capture now carries Claude traffic in addition to GPT, DeepSeek,
  Gemini, GLM, images and video. Its default 256 MB budget may need measuring
  after the channel switch; the relay's engine budget is separate.
- Events published between the 11-28 rollout and this change with source
  `none` remain unassemblable until a backfill reads their stored request
  bodies.

## Verification

`go test ./pkg/sessioncapture ./service ./setting/operation_setting
./relay/channel ./controller` with no database DSNs. The new unit tests cover
both `metadata.user_id` formats, UUID normalization, plain user IDs and invalid
JSON; the relay integration test drives a Claude request through `doRequest`
and asserts the envelope's session key and source, including the header
fallback. The channel tests now assert that a `gpt-load` channel and an
explicitly excluded channel copy nothing, while a direct channel does.

After deployment, a new direct Claude event must show
`session.source = "claude_code_session"` and a UUID key, and the next daily
export must include the session.
