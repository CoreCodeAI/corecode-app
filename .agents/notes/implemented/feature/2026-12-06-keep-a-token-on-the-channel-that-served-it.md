# Agent Note: Keep a token on the channel that served it

Status: implemented

## Problem

Claude requests carry a cache prefix that an upstream keeps for five minutes or, when the
request asks for it, an hour. Serving a session on a different upstream account re-writes
that prefix at 2x the input price instead of reading it at 5% of it. The affinity pin
already binds a session to a channel, but it covers only requests whose body carries the
rule's key, and it was recorded after the response finished: a client that disconnected
mid-stream, an upstream error, or a replacement process left no pin, so the next turn went
to the weighted selection and re-wrote the prefix. Measured on 2026-12-06, 21% of the
excess cache-miss volume on the weakest channel came from sessions that had moved, not
from the channel itself.

## Decision

Two changes, both in the routing layer.

The pin is recorded before the response starts, right after the channel is attached to the
context, and cleared when the response status reaches 400. The call after `c.Next()`
remains, because `switch_on_success` corrects the pin to the channel that actually served
a retried request.

A second, coarser binding covers what a rule pin cannot: `<token id>:<using group>:<model>`
records the channel that served the token's previous request, for
`channel_affinity_setting.last_channel_ttl_seconds` (600 by default, 0 disables it). It is
read only when a rule matched the model, path and user agent and its pin missed, so a model
no rule covers keeps the weighted selection, and a session's first request still spreads
across channels.

The fallback is dropped when the channel that served the request can no longer serve it,
through the same branch that clears the pin.

## Alternatives considered

Keying the fallback on the session id would repeat what the rule pin does and miss exactly
the requests the rule cannot key. Keying it on the user id would pin every conversation of
a user to one channel, which the session rule deliberately avoids. Making
`session_affinity` strict would turn a missing pin into an error for every client that
omits `metadata.user_id`. A longer rule-pin lifetime does not help: the loss is not expiry.

## Consequences

A token stays on one channel for ten minutes after its last request even when the rule that
covers it cannot key the request, so a channel that degrades silently keeps that token
until the fallback expires or a request fails. The option is one row in the routing policy
snapshot; the console shows it under the affinity cache settings.

## Verification

`service/channel_affinity_last_channel_test.go` covers the fallback selecting the previous
channel, a rule pin winning over it, a model no rule covers, the fallback disabled by a
zero lifetime, a request with no token id, and the whole-cache purge. The routing policy,
service, middleware and model package tests pass, as do the console tests for the settings
form and the locale parity checks.
