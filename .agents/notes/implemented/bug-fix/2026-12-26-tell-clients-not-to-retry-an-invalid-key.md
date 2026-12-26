# Agent Note: Tell clients not to retry an invalid key

Status: implemented

## Problem

A mistyped key is the most common way for a first setup to fail, and Claude Code hides it. It retries
a 401 ten times over about 3 minutes. The terminal names the reason from the third attempt on, and
`claude -p` prints nothing until the end.

## Decision

- **A 401 for an invalid API key carries `X-Should-Retry: false`.** `middleware.abortInvalidToken`
  sends it for a key that is unknown, disabled, expired or out of quota, and for the key of a deleted
  account. Anthropic's and OpenAI's SDKs read the same header.
- **A database failure keeps its 500 without the header**, because a retry may succeed.

Claude Code 2.1.358 with `apiKeyHelper` still asks the helper for a new key after such a 401 and sends
the request again with it, so a rotated key works as before.

## Alternatives considered

- **Answer 403, which Claude Code does not retry.** 401 is the documented status for a bad key, and
  clients use it to ask for a new one.
- **Send the header with every error that a retry cannot fix.** The others already have a status that
  Claude Code sends once, such as 402 and 403. The daily quota of a key answers 403 for this reason.

## Verification

- `TestTokenAuthTellsClientsNotToRetryAnInvalidKey` covers an unknown key, a disabled key, a valid key
  and a database failure. It fails without the header.
- Claude Code 2.1.358 with a wrong key against a local build: one request, and
  `Failed to authenticate. API Error: 401 Invalid token` after 1 second.
