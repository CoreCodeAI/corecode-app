# Agent Note: Keep cache breakpoints from OpenAI Chat to Claude

Status: implemented

## Problem

A client calling `/v1/chat/completions` for a Claude model can mark prompt-cache
breakpoints with `cache_control` on a content part, as OpenRouter and LiteLLM accept. The
conversion to Claude Messages dropped every one of them twice: `Message.ParseContent`
built each part without the key, and `OpenAIChatRequestToClaudeMessages` copied only the
text of system and message parts.

Without its breakpoints a request either misses the cache or caches only where a later
layer adds one. On 2026-11-30 one customer's Claude Code, sent through a local proxy to
OpenAI format, paid about $463 in four days for requests that read nothing from the cache
and wrote 185k tokens each.

## Decision

- `ParseContent` keeps a part's `cache_control` on the `MediaContent` it builds, as the
  struct's existing `CacheControl` field already declared.
- The converter copies it onto the Claude block made from the part: system text, message
  text, and image or document blocks.

## Alternatives considered

- **Read the key from the raw parts in the converter alone.** `ParseContent` skips parts
  it cannot read, so the raw list and the parsed list do not line up by index.
- **Add breakpoints the client did not set.** It changes billing for every OpenAI-format
  caller and guesses where their prompt stops repeating.

## Consequences

- Breakpoints pass on as the client set them. Claude rejects a request with more than
  four, as it does on `/v1/messages`; the relay does not trim them.
- The Mistral and Zhipu V4 adaptors re-encode parsed parts, so a `cache_control` a client
  sends now reaches those upstreams too. Production had neither channel type when this
  shipped.
- Tool-result content was already passed through unchanged and is not affected.

## Verification

- `TestOpenAIChatRequestToClaudeMessagesKeepsCacheControl` decodes a client body with
  breakpoints on a system part, a text part and an image part, and finds each on its Claude
  block and none on the unmarked part. On `origin/main` it fails on all three.
