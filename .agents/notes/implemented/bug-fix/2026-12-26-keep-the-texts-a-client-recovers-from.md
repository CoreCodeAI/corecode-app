# Agent Note: Keep the error texts a client recovers from

Status: implemented

## Problem

Since `2026-12-16-public-relay-errors.md`, a customer reads one fixed sentence for every upstream 400:
"could not process this request. Check the model and request parameters." Claude Code decides from
the vendor's sentence how to go on. Without it, it sends the same request again, and every later turn
of the conversation fails too. When the prompt is too long, `/compact` by hand fails the same way,
because its own request is refused with the same fixed sentence.

Claude Code 2.1.358 against a stand-in upstream, three to six turns per conversation:

| The upstream refuses because | With the vendor's sentence | With the fixed sentence |
| --- | --- | --- |
| the prompt is too long | compacts and answers | every turn fails |
| an image is too large or unreadable | leaves the image out and answers | every turn fails |
| input plus `max_tokens` exceed the window | lowers `max_tokens` and answers | every turn fails |
| an optional field is unknown (`output_config.effort`) | leaves the field out and answers | every turn fails |
| a thinking block was changed or signed elsewhere | leaves the blocks out and answers | that turn fails |

## Decision

`PublicRelayError` keeps the sentence when a 400 contains one of a fixed list
(`clientRecoveryTexts` in `service/public_error.go`): those Claude Code recovers from, and those for
which it names the next step (a broken PDF, mismatched tool results).

- A pattern admits fixed words, numbers and request paths that start at a field of the Messages API.
  Only the match is copied. Group names, request IDs and other provider text stay out, as before.
- An invalid thinking signature keeps the vendor's sentence and gets the `/clear` hint behind it, as it
  did before 2026-12-16. Clients that cannot recover still read the hint.
- Status, error type, retries, billing and operator logs do not change.

## Alternatives considered

- **Pass every upstream 400 through.** That brings back the group names and provider messages the
  earlier note removed.
- **Compact or drop images in the relay.** The relay would rewrite a customer's conversation without
  telling them, and Claude Code already does it.

## Consequences

The sentences are Anthropic's. If it rewords one, the customer reads the fixed sentence again until the
list follows. A new Claude Code release can act on more sentences than the list has.

## Verification

- `TestPublicRelayErrorKeepsTheTextsAClientRecoversFrom` wraps each sentence in provider text and
  expects the sentence alone; provider names in the place of a request path get the fixed sentence.
- The table above, measured with the real client directly against the stand-in. Through a local build,
  the first four rows fail on `main` and pass with this change. The last row already passes on `main`,
  because the relay resends such a request without the blocks.
