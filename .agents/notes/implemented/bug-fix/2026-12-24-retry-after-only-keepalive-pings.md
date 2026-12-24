# Agent Note: Retry another channel when the client has received only pings

Status: implemented

## Problem

A streaming request gets an SSE comment, `: PING`, every 15 seconds while it waits for the
upstream. The first ping commits the response, so `c.Writer.Written()` became true and the relay
loop stopped with `response_already_started`. An upstream that failed after 15 seconds therefore
ended the request on its first channel, although the client had received no output and other
channels were available.

In the seven days to 2026-12-24, 3,325 streaming requests from 99 users ended with a 429 or 5xx
after one attempt of 15 seconds or more. 307 were a 524 from an upstream behind a 120-second
proxy timeout, and 2,702 were a 500, mostly account waits in the pool.

## Decision

- `helper.PingData` counts the bytes of the pings it writes, in a counter kept on the request
  context. `helper.ResponseHasOutput` compares that count with the size of the response: equal
  means the client has received only pings.
- The relay loop refuses a retry when `ResponseHasOutput` is true, instead of when anything was
  written. The status codes that retry, the retry budget and channel selection are unchanged.
- The keepalive keeps running between attempts, so the stream does not go silent.
- When the last attempt fails too, the client gets one error event on the open stream, as before,
  and the reservation is refunded.

## Alternatives considered

- **Shorten the upstream's wait below the ping interval.** This works for the account pool, whose
  wait is ours to set. It does not reach a third party's 120-second timeout.
- **Send the first ping later.** Clients and proxies on the path drop a silent connection, which is
  what the ping prevents.
- **Set a flag at each output write.** Output is written from many handlers and wrappers. Counting
  the one thing that is not output needs a change in one place, and an uncounted write is treated
  as output, which refuses the retry.

## Consequences

- A request can now wait through several slow failures before it answers or fails. With a
  120-second timeout per attempt that can take minutes; the pings hold the connection.
- A supplier may charge for an attempt that timed out on its side. Non-streaming requests already
  retried those statuses.
- An empty upstream stream that ends after a ping is now retried as well. This replaces that case
  in [Fail an empty upstream stream](2026-12-12-fail-an-empty-upstream-stream-instead-of-billing-it.md).

## Verification

- `TestRelayRetriesAnotherChannelAfterOnlyKeepAlivePings` runs the whole relay: the first channel
  fails after a ping, the second answers, and the client receives one answer and one charge.
- `TestRelayReportsOneErrorWhenEveryChannelFailsAfterPings` covers the last failure. Both tests
  fail with the previous condition restored.
- `TestResponseHasOutput` covers a running pinger, output before and after a ping, and headers
  without a body. It passes under the race detector.
