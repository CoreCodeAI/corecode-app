# Agent Note: Leave a streaming channel that sends nothing

Status: implemented

## Problem

Some suppliers accept a streaming request and then send nothing until Cloudflare, in front of
them, gives up after about 120 seconds with a 524 or 502. The relay can then move to another
channel, but the customer has already waited two minutes. In the 7 days to 2026-12-24, 341 of 425
gateway failures on channel 67, 40 of 163 on channel 71 and 23 of 27 on channel 19 came after more
than 60 seconds, most of them after 110.

A first byte after 60 seconds is rare in successful streams: 251 of 63,309 on channel 67, 123 of
52,658 on channel 71 and 3 of 59,512 on channel 41. Channel 66 is the exception with 841 of
17,158, and nearly all of those spent the time uploading the request.

## Decision

- **An option sets the limit.** `RelayStreamFirstByteTimeoutSeconds` is a request policy option,
  0 (off) by default and at most 1800. The console shows it with the retry budget when the server
  offers it.
- **The limit covers the attempt until the response headers arrive**, including the upload of the
  request. A response that has started is never cut.
- **It ends an attempt as a 504**, which the retry rules already move to another channel, and
  which appears in the error log like any other failed attempt.
- **It applies only when another channel can take over** (`service.StreamFirstByteTimeout`):
  retries are left, 504 is a retry status, the session is not held to its channel, and an enabled
  channel in the request's groups has not been tried. Otherwise the relay keeps waiting, because a
  slow answer is better than none.
- **A conversation stays with the exclusive channel that owns it.** Since
  [that move](2026-12-24-move-exclusive-sessions-off-a-failed-channel.md) is for good, the relay
  makes it when the channel fails, not when it is slow.
- **Non-streaming requests are not limited.** Their headers arrive with the whole answer, so a
  long wait is normal.

The console said that 504 and 524 are never retried. That has been wrong since they became retry
statuses, and the text now names only 2xx.

## Alternatives considered

- **Lower `RELAY_RESPONSE_HEADER_TIMEOUT`.** It applies to every request, streaming or not, and
  also when no other channel exists.
- **Send the same request to a second channel and take the first answer.** Every slow request
  would be paid for twice, including those the first channel was about to answer.
- **A limit per channel.** One value fits the channels measured above.

## Consequences

The supplier may still bill an attempt the relay leaves, and the next channel starts with a cold
prompt cache. The customer pays only for the answer they receive.

## Rollout

Nothing changes on release. 60 seconds fits the figures above. After setting it, watch the 504
errors with "upstream sent no response within" by channel, and the share of them that a later
attempt answered.

## Verification

- `controller/relay_first_byte_timeout_test.go` runs the whole relay against two upstreams: a
  stalled channel is left and only the answer is charged; the relay waits when there is no other
  channel, no retry or no attempt left, for a non-streaming request, and on the last untried
  channel; the channel it left stays enabled; a bound exclusive session waits for its owner.
- `relay/channel/api_request_first_byte_test.go`: the upstream request is canceled at the limit,
  and a stream that has started outlives it.
- `TestRequestPolicyDatabaseMatrix` covers persistence and rejected values; `routing.test.tsx`
  covers the console field with and without server support.
