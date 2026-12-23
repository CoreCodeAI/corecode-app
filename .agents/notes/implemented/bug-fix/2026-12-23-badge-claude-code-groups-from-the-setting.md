# Agent Note: Badge Claude Code groups from the client setting

Status: implemented

## Problem

The pricing page's group cards showed a "Claude Code" badge on any group whose
description contained "Claude Code". On 2026-12-23 that badged Gemini-Ultra, whose
description recommended using it in Claude Code, although the group accepts every
client. It also left 「渠道满血Claude （仅限CC）」 unbadged, a group that accepts only
Claude Code but whose description does not name it.

## Decision

- `GET /api/pricing` adds `claude_code_only_groups`: the usable groups listed in
  `claude_code_client_setting.groups`, sorted. This is the setting the gateway
  enforces, and `GET /api/user/self/groups` already reports it per group as
  `claude_code_only`; the pricing page is public, so it needs the list in its own
  response.
- `PriceBoard` badges a group only when it is in that list. A description no longer
  decides it.
- The field is added, not changed. A console released before the server reads no
  list and shows no badge, which is wrong in the safe direction until the server
  ships.

## Verification

- `TestClaudeCodeOnlyGroupsFollowTheClientSettingNotTheDescription` checks the list
  follows the setting, skips groups the viewer cannot use, and ignores descriptions.
- `price-board.test.tsx` "badges only the Claude Code only groups" fails against the
  description match (run on 2026-12-23) and passes with the list.
- Production on 2026-12-23 lists 「渠道满血Claude （仅限CC）」 and
  「Claude 满血自建号池（仅限 CC）」 in the setting, so those two cards carry the badge.
