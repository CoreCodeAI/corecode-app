# Agent Note: Bill an OpenAI-format client that left before the usage at the cache-read rate

Status: implemented

## Problem

An OpenAI-format stream reports its usage in the last frame. When the client
disconnects first, new-api closes the upstream and never sees that frame, so it
bills the local prompt estimate. All of the estimate was charged as uncached
input, on Chat Completions, on Responses over HTTP and WebSocket, and on the
two conversions between them.

Agent sessions read most of their prompt from the cache. Among GPT streams that
finished normally in the 2 days to 2026-12-25, 84% of the prompt tokens were
cache reads. An interrupted turn could therefore cost several times what the
same turn cost when it finished. The Claude path has billed the cache-read rate
since [2026-10-29](2026-10-29-floor-a-client-gone-before-usage.md).

## Decision

`service.FloorClientGonePrompt` records the estimated prompt as cached tokens
when the stream ended `client_gone`. It runs only where the prompt comes from
the local estimate because the upstream reported none. `PromptTokens` keeps the
full estimate, since OpenAI usage counts cached tokens inside it, and settlement
prices the cached part through the existing path. Output is still billed from
the text that was streamed. A stream that the upstream breaks off, or that times
out, still bills the estimate as uncached input.

## Alternatives considered

- **Apply the model's usual hit rate.** It would be closer on average, but the
  charge would depend on other customers' traffic and could not be explained
  from the request itself.
- **Keep reading the upstream after the client leaves.** It would obtain the
  real usage, but the upstream would generate and bill output nobody receives.
- **Apply the floor only when no output was delivered.** Most of these requests
  had delivered some output, and their prompt was overcharged in the same way.

## Consequences

- Claude reports input usage in its first frame, so its floor covers only
  clients that received nothing. Here a client can receive the whole answer,
  leave before the last frame and pay the cache-read rate for a cold prompt. It
  still pays for the output. Watch the share of `client_gone` streams per user.
- The logged cached tokens of these requests are an estimate, and channel
  affinity statistics count them as cache hits.
- Native Gemini streams keep their own fallback and are unchanged.

## Verification

`TestStreamClientGoneBeforeUsageBillsCacheReadFloor` covers the four HTTP paths,
each with the client leaving and with the upstream breaking off. The client
cases fail without the change. The WebSocket path settles through the same
accumulator as Responses over HTTP.
