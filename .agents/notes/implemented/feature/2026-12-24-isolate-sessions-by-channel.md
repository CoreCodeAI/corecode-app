# Agent Note: Keep exclusive conversations on their first channel

Status: implemented

## Problem

A conversation may carry signed thinking blocks that another upstream cannot resume.
A successful fallback can therefore make the next turn fail. Channel priority alone
cannot distinguish a new conversation from one that already has an owner.

## Decision

Let the operator opt a channel into session exclusivity. A new conversation can
choose it by priority and weight. Once bound, that conversation cannot move back
to a recovered primary. Ordinary conversations may retry on ordinary channels.
The [session identifier](2026-12-04-bind-claude-channel-affinity-by-session-id.md)
belongs to one conversation. A token's last channel does not establish ownership.

Reserve the first turn before picking a channel. A concurrent turn gets HTTP 409
until the first succeeds or exits. Only the reserving request can publish the
binding or release it. A one-hour expiry bounds the cost of a crashed worker.

## Alternatives considered

A strict affinity rule for every Claude request would also prevent failover between
compatible channels. A longer affinity timeout would still let an error clear the
binding and would not keep ordinary conversations off exclusive channels.

## Consequences

A failed or disabled exclusive channel
[loses its conversations](2026-12-24-move-exclusive-sessions-off-a-failed-channel.md)
to ordinary channels. In a group without ordinary channels they are interrupted.
Disable the channel without removing its group or clearing its exclusivity, so that
other conversations stay out when it returns.

## Verification

Exercise priority recovery, failures, ordinary retries and missing ownership in
routing tests. Local routing tests cannot verify an upstream's signature policy.
