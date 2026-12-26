# Agent Note: Let a client switch models after a refusal

Status: implemented

## Problem

Claude Code answers a refusal by moving the session to an older model
(`code.claude.com/docs/en/model-config#automatic-model-fallback`). Through this relay it never got
that far. Version 2.1.354 first asks the refusing model once more, with the
`fallback-credit-2026-06-01` beta, and asks the older model only after a second refusal. The
violation guard recognizes a held conversation by its human messages, whatever the model
([rule](../bug-fix/2026-11-15-stop-an-unchanged-resend-of-a-held-conversation.md)), so it stopped
the repeat with a 400. The turn ended in an error on the model that had refused.

`refusal_fallback_setting` answers such a request from a lower model on the relay's side
([design](2026-12-23-answer-a-refused-request-from-a-lower-model.md)). It is off, and corecode.live
tells customers that the model they ask for is never swapped.

## Decision

- **A held conversation passes to a model that may answer it.** The refusal's category must be one
  Anthropic names a fallback for, and the asked model must be below the refusing one in its chain.
  Both come from `refusal_fallback_setting.categories` and `.chains`, enabled or not, so there is one
  list to keep. Any client may do this, and so may a person who picks the older model by hand. The
  guard's verdict is `switch`. The risk gate then skips its similarity check, because the refused
  message is always similar to itself.
- **Claude Code's repeat gets the refusal it already had.** `helper.ClaudeRefusal` answers with
  `stop_reason: refusal`, the recorded category and an explanation that says the request was not
  forwarded. Nothing goes upstream and nothing is charged. Other clients still get the 400, whose text
  tells a person how to go on.
- **Only when the switch can succeed.** The 400 stays when the key can reach none of the older models:
  its limits leave them out, or no channel of its groups serves them. A switch would leave that session
  on a model the key cannot reach. A model of the chain that is not served is skipped. Fable 5.1 heads
  the chain of Fable 5.2 and corecode.live does not sell it, while Claude Code goes to Opus 5 or 4.8.
- **A second refusal still blocks the conversation.** When the older model refuses as well, the guard
  treats it as any quick second refusal. One conversation costs a pool account no more refusals than it
  could before.

## Alternatives considered

- **Turn `refusal_fallback_setting` on.** The relay would then change the model, which the site says
  it does not do.
- **Forward the repeat.** The upstream refuses it again, and the second refusal blocks the
  conversation before the older model is asked.
- **Repeat the refusal to every client.** One that does not switch models would show an empty answer.
- **Allow only the exact target of each category.** The chains already hold Anthropic's permitted
  targets, and a person may pick any of them.

## Consequences

- The client chooses the model and shows the switch. The usage log has one row for the refusal and one
  for the answer, each under the model that was asked and at its price.
- A refusal without a category is repeated too, and Claude Code then shows its own message instead of
  switching.
- To go back to a 400 for every repeat, save an empty `refusal_fallback_setting.categories`.

## Verification

- Claude Code 2.1.354 against this relay built from the branch, on SQLite, with a stand-in upstream
  that refuses chosen models. `claude -p` moved from Opus 5.6 and Opus 5.5 to Opus 4.8 and from Sonnet
  5.6 to Sonnet 5 on `cyber`, and from Opus 5.6 to Opus 5 on `bio`. The upstream saw one refused
  request and one answer each time, also with 1 ms between client and relay. The interactive client
  showed `Switched to Opus 4.8` and stayed there for the next message. The same run on the base commit
  ends at the 400.
- The same client on every model from Fable 5.2 to Haiku 5.5 with each of six categories, on a relay
  that serves all of them but Fable 5.1. Each switch in the official table happened, to the model the
  table names. The one difference is `cryptanalysis` on Fable 5.2, which goes to Opus 4.8 instead of
  Fable 5.1. Without the skipping, `bio` and `frontier_llm` on Fable 5.2 end at the 400.
- The first build passed its tests and still ended at the 400 there: it looked for the older model with
  the relay's own fallback planner, which never leaves a session's bound channel. The tests now bind
  the session as Claude Code's requests do.
- `controller/relay_model_switch_test.go` runs the whole relay for the switch and for each case that
  must not become one. Six mutations (the pass, the repeat, the client check, the check that the key
  can reach the model, the category check, the similarity exception) each fail a named test.
- `go test ./service ./controller ./relay/... ./setting/... ./model ./middleware ./router ./constant`
