# Agent Note: Forward the Claude Code session header

Status: implemented, pending merge

## Problem

The "claude cli trace" affinity rule forwards a fixed list of Claude Code headers to
the channel. `X-Claude-Code-Session-Id` was not on it, so no upstream saw which
conversation a request belonged to. The sub2api pool behind channel 35 records the
header as `usage_logs.session_id` and forwards it to its own upstreams. Without it,
every row there had no session.

## Decision

- **The default rule forwards `X-Claude-Code-Session-Id`.** It is appended to
  `claudeCliPassThroughHeaders` and to the two console templates that rebuild the
  default rule. Real Claude Code sends it on every request, so a channel sees the same
  header the client sent.
- **Production was changed first.** On 2026-12-11 09:14 UTC the live
  `channel_affinity_setting.rules` gained the header through
  `PATCH /api/option/request_policy`. From 09:15:45 UTC, sub2api recorded a session on
  108 of 112 requests. This change keeps a fresh install and a console reset in step
  with production.

## Verification

- `TestClaudeAffinityTemplateForwardsSessionHeader` runs the default rule's template
  and reads the header on the outgoing request. It fails with the header removed from
  the list.
