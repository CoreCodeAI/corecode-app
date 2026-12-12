# Agent Note: Count stream text for every client format

Status: implemented

## Problem

When an OpenAI-type channel streams without usage, `OaiStreamHandler` bills the estimated
prompt plus a completion counted from the streamed text. `processTokenData` collects that text,
and it chose the chunk shape by relay mode: Chat Completions chunks for
`RelayModeChatCompletions`, Completions chunks for `RelayModeCompletions`, nothing otherwise.
A Claude Messages request runs with relay mode 0 (`/v1/messages` has no mode of its own) and a
Gemini native request with `RelayModeGemini`. Both reach an OpenAI-type channel through
`OaiStreamHandler`, which receives Chat Completions chunks and converts them on the way out. The
switch collected no text for them, so such a stream with text and no upstream usage billed zero
completion tokens.

The switch came from upstream new-api 47c297794 (2025-03-13), the commit that first converted
OpenAI-channel streams for Claude clients. At that time the relay mode selected between the
two chunk shapes of the client's own endpoint. Nothing else counts the text for these formats:
the Claude and Gemini converters read the usage `OaiStreamHandler` returns. The skip guarded
no double count.

## Decision

- `processTokenData` parses a chunk as Chat Completions when the relay mode is Chat Completions
  or the relay format is Claude or Gemini. Completions keeps its own shape.
- The count comes from the same chunks the converters send to the client: content, reasoning,
  tool names and arguments, and 7 tokens per tool call, as the OpenAI format already counts.
- Upstream usage still replaces the local count in every format.
- The same branch records the returned model (`ObserveResponseModel`), so a model mismatch is
  now flagged for these two formats too.

## Alternatives considered

- **Add relay mode 0 and `RelayModeGemini` to the Chat Completions case.** Relay mode 0 is any
  request whose path names no mode, so the relay format states the condition exactly.
- **Count the converted Claude or Gemini events.** The text is the same as in the source chunks,
  and a second parser per format would have to keep up with both converters.

## Consequences

- A Messages or Gemini native request over an OpenAI-type channel whose stream carries no usage
  bills the completion it delivered, as an OpenAI chat request already did.
- OpenAI chat and Completions requests are counted as before.

## Verification

- `TestStreamWithoutUsageCountsCompletionInEveryFormat` (`relay/channel/openai/stream_local_count_test.go`)
  streams text, reasoning with text, and a tool call without usage in the OpenAI, Claude and
  Gemini formats. Each must bill 4,000 prompt tokens and the completion `main` gives the OpenAI
  format: 12, 11 and 23. Against `main` in a detached worktree the six Claude and Gemini cases
  fail with a completion of 0; the three OpenAI cases pass.
- `TestStreamUpstreamUsageWinsOverLocalCount` streams text with usage of 7 prompt and 3
  completion tokens; all three formats bill 7 and 3, on `main` and with the change.
- With `web/dist/index.html` stubbed as CI does, `go vet ./...` and `go test ./...` pass in the
  root module.
