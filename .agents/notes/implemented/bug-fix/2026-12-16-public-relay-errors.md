# Agent Note: Keep provider diagnostics out of customer errors

Status: implemented

## Problem

An upstream gateway returned 503 with a routing group and its own request ID.
When a retry found no other route, the relay returned that failure verbatim.
Masking URLs did not remove group names or arbitrary error fields.

## Decision

The relay uses the original error for retry selection, accounting and operator
logs. At delivery it builds a protocol-specific error from CoreCode messages,
status and the local request ID. It preserves recovery signals such as a missing
message thread and a valid retry delay. Task decoders log their reasons instead
of listing candidate plugins in the reply. Customer log queries and exports
project historical errors at read time, without changing stored rows.

## Alternatives considered

Matching known names would miss new channels, metadata and translated messages.
Replacing the original error before deciding whether to retry would lose the
503 model-not-found signal that excludes the failed route.

## Consequences

Clients receive less detail about provider-side validation. Support can use the
CoreCode ID to find the original attempt. This changes error presentation, not
availability, group membership or routing. Successful model text is not filtered.

## Verification

The base exposed provider text in HTTP replies, streams and user logs.
`TestUpstreamWithoutChannelIsNotAskedAgain` checks both Messages and Chat,
matching response IDs to the stored attempt and preserving alternate-channel
retry. `TestResponsesStreamOutcomesPreserveAccounting` covers SSE and WebSocket
terminals. `TestUserErrorLogsHideProviderDiagnostics` compares customer and
operator views. The fixtures use local providers, not production traffic.
