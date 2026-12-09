# Agent Note: Recognize client checks that start with the tool list

Status: implemented

## Problem

The violation guard counts a refusal of a request Claude Code writes on its own, a client check,
against no one. It recognized one only when the customer's latest message started with
`<transcript>`. Newer Claude Code clients put a `<tools-used-before-summary>` block first. Auto
mode's check of a compacted session sends the block with the placeholder
`unreadable-tools-used-before-summary` and then the `<transcript>`. The tool-use summary request
sends the block listing real tool names, then `Tools completed:` and each tool's input and output.
Neither text comes from the customer.

From 2026-11-26 to 2026-12-09 11:46 Beijing time, 27 refusals of these two shapes were judged as
the customers' own `reasoning_extraction`, across seven users: 16 warnings, 8 merged and 3
suspensions. User 5275 was suspended twice on 2026-11-26. User 657 was suspended on 2026-12-09
after three warnings in 40 minutes, every one an auto mode check, and was warned again minutes
after the lift. The
risk gate's hard rules have the same blind spot: `riskpolicy.ClientGenerated` skipped
`<transcript>` but matched the same turns when the tag came first.

## Decision

A human message that starts with either `<transcript>` or `<tools-used-before-summary>` is a
client check (`clientCheckPrefixes`, `clientCheckMessage`). The same test decides both whether a
refusal is recorded as `client_check` and whether a request is stopped after `ClientCheckLimit`
refused checks. `<tools-used-before-summary>` joins `clientGeneratedPrefixes`, so the hard rules
skip those turns too.

Only lenient categories qualify, as before, so a client that copies the tag cannot hide a refusal
of another category. Copying it can at most use up the customer's own client check allowance.

## Alternatives considered

**Match `<transcript>` anywhere in the opening block.** It would leave the tool-use summary
counted. That shape caused both of user 5275's suspensions.

**Strip the tag before the prefix test.** It needs a parser for a client format that has already
changed once. A list of prefixes takes the next one as a one-line change.

## Consequences

Records stored before this change keep their actions. Clearing the warnings and strikes they
caused takes a lift per user. A customer whose tool-use summaries keep being refused hits
`ClientCheckLimit` and has them stopped for a day, just as auto mode checks already were.

## Verification

`go test ./... -count=1` passes on SQLite, with CI's empty `web/dist` placeholder. `TestViolationStrikePolicy` adds a case that sends both production shapes. Both must be recorded
as `client_check`, the next check is stopped at the limit, and a `bio` refusal under the tag still
suspends. `TestHardRulesSkipClientGeneratedTurns` adds both shapes. On `origin/main` the first case
records `warn` and `merged`, which matches production, and the second hits `hard_regex`. Both pass
with the change.
