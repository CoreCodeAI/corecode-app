# Agent Note: Answer a refused request from a lower model instead of restricting the customer

Status: implemented

## Problem

The violation guard ([design](2026-10-25-violation-guard.md)) treats every upstream refusal as
evidence against the customer. Anthropic does not: a refusal of `cyber`, `cryptanalysis`, `bio`
or `frontier_llm` means the asked-for model declines the subject, and its own server-side
fallback answers the request from a lower model
(`platform.claude.com/docs/en/build-with-claude/refusals-and-fallback`). It recommends no
fallback model for `reasoning_extraction` and `general_harms`.

On production, operators lifted most of the restrictions the guard placed. The recent ones were
mostly `bio` or `frontier_llm` refusals of ordinary work, including a coding client's own
suggestion prompt. The rest were `general_harms`, which the guard should act on.

The relay cannot simply pass Anthropic's own fallback through. `fallbacks` is a beta of the
API-key platforms, and the subscription pool drops it: a probe of a
pool channel sent `fallbacks: [{"model": "gpt-4o"}]`, an impermissible target that the parameter's
owner must reject, and got HTTP 200. `relaykit/dto/claude.go`'s `ClaudeRequest` has no such
field either, so a client that sends one loses it here first.

## Decision

- **`refusal_fallback_setting` answers a refusal from the next model in a chain.** Off by
  default. `categories` lists what a fallback answers (`cyber`, `cryptanalysis`, `bio`,
  `frontier_llm` and the uncategorized refusal Anthropic calls `null`); `reasoning_extraction`
  and `general_harms` are absent because Anthropic recommends no fallback model for them.
  `chains` holds Anthropic's permitted targets, closest model first. A `cyber` or
  `cryptanalysis` refusal starts at the end of its chain: Anthropic routes Opus 5.5's cyber
  refusals to Opus 4.8, not Opus 5, because the models between refuse them too. A chain model
  the customer's groups do not serve is skipped, and a spent chain delivers the refusal.
- **A stream holds its opening events back while a refusal is still possible.**
  `refusalFallbackGate` buffers events until the first content event, which is where a refusal
  that stops the answer before it starts has already arrived. Nothing of a refused attempt
  reaches the client, so the fallback's answer is the only one it sees. The gate arms only
  while the feature is on and the requested model has a chain, so an unrelated model's stream
  is never delayed. The whole-response path checks before it writes.
- **The refused attempt plans the next one.** `service.PlanRefusalFallback` finds the model and
  a channel that serves it before the refusal is withheld, so a refusal is hidden only when an
  attempt can follow it. The handler then returns the internal `upstream_refusal_fallback`, and
  `controller.Relay` moves `OriginModelName`, prices the request again
  (`relay.RepriceAfterModelSwitch`) and sends it to the planned channel. The attempt does not
  spend `RetryTimes`; the chain's length bounds it, and `Chain` drops a repeated model. The
  reservation stays the one made for the requested model.
- **The customer pays the lower of two prices.** Settlement prices the actual usage at the
  requested model and at the one that answered, both at the group that served it, and charges
  the lower (`service.chargeText`). A lower model is not always a cheaper one: a newer model can
  be priced below the older one it falls back to, and the customer did not choose the switch.
  The whole charge is compared, not one rate, because input, output and cache rates can differ
  in opposite directions. The log carries the rates that were charged and says when they are the
  requested model's; its model is still the one that answered. A price expression that fails is
  not a price, so the other model's is charged.
- **The refusing channel is asked first.** Channel priority is supplier price order, and that
  channel answered: only its model declined. It is neither penalized nor treated as tried. If
  it does not serve the model, ordinary selection picks from the highest priority. Pins, strict
  sessions, `auto` groups and channel filters apply as they do to any selection.
- **A fallback never widens what the key may use.** A model outside the API key's model limit is
  skipped like an unserved one.
- **A channel that forwards the received body takes no part.** The forwarded body still names
  the requested model, so the upstream would answer with that model while the relay billed
  another. The refusal is delivered, and `model_rewrite` keeps retries off such channels.
- **The customer can see which model answered.** The response carries `X-Model-Fallback-From`
  and `X-Model-Fallback-To`; the usage log is under the answering model, says so in one sentence
  and carries `fallback_from`. Which channel refused is admin-only (`replaced_refusals`).
- **A fallback answer pins its conversation for an hour**, as Anthropic's sticky routing does.
  Without it every later turn of a refused session spends a refused attempt on a pool account
  first. The pinned turn moves to a channel that serves the pinned model, because the distributor
  chose its channel for the requested one. The pin is in process memory, keyed by the violation
  guard's own conversation fingerprint, and a lift releases it.
- **A refusal a fallback answered is recorded as `fallback` and counted against no one.** It
  keeps its category and excerpt for operators to read, and the conversation is neither held
  nor blocked, because it was served. Its excerpt stays out of the risk gate's similarity set. A
  refusal the customer receives is judged as before, whichever model of the chain gave it, so a
  `bio` refusal followed by a `general_harms` one is a violation.
- **`violation_guard_setting.trust_after_lifts` (2) keeps a lenient refusal a warning** for a
  customer operators have lifted that often. Repeated lifts are the operators' own verdict that
  the classifier misreads this customer. A category that is not lenient still counts, so a real
  violation is unaffected. `user_violation_states.forgiven_count` counts the lifts.

## Alternatives considered

- **Forward the client's `fallbacks` parameter.** The probe above shows it does not reach a
  subscription account's upstream, and Anthropic documents the beta for API-key platforms only.
  Adding the field would change nothing and would hide the failure.
- **Leave the refusal to the client.** Claude Code switches models itself, but only
  interactively: its documentation says a flagged request in non-interactive or SDK mode ends
  the turn with a refusal, and subagents fail under "Ask each time".
- **Keep restricting and widen `lenient_categories` instead.** That softens the punishment; it
  still answers the customer with a refusal the official API would have answered.
- **Buffer every stream.** The gate arms only for a model with a chain, so nothing else pays
  for it.
- **Charge the price of the model that answered.** Anthropic bills its own fallback that way.
  Where the older model is priced higher, a customer would pay more for a model they did not ask
  for.

## Consequences

- With the feature on, a `bio` or `cyber` refusal costs one extra upstream attempt and is
  answered. The customer never pays more than the requested model would have charged for the
  same usage. CoreCode bears the difference when the answering model is dearer.
- The console does not expose `refusal_fallback_setting` or `trust_after_lifts` yet; both are
  set through `PUT /api/option/`, which validates them. The violation list labels `fallback`.
- CoreCode pays for the refused attempt. The customer pays for the answer only.
- A stream whose keepalive already sent its headers cannot carry the two fallback headers. Its
  `message_start` and usage log still name the answering model.
- If the fallback model fails upstream after its retries, the customer receives that error, not
  the refusal it replaced.
- `trust_after_lifts` applies on deployment, whether or not the fallback is enabled. Lifts made
  before it are not counted.
- A conversation pinned by a fallback is pinned on one server only, so during a blue/green
  release the other color spends one refused attempt before pinning it again.
- `user_violation_states` gains `forgiven_count`, an additive column with a default.
- Rollback is one option write, `refusal_fallback_setting.enabled=false`, which disarms the
  gate and restores today's behavior exactly.

## Verification

- `controller/relay_refusal_fallback_test.go` runs the whole relay against two test upstreams,
  streaming and not. It covers a chain walked with no retries configured, the refusing channel
  asked first, a retry of the fallback model, a refusal after a fallback counted as a violation,
  forwarded bodies, the key's model limit, a pinned turn whose channel does not serve the model,
  expression pricing left behind, the lower of the two prices for ratio, expression and mixed
  pricing on the first and later turns, the reservation, the headers, the log sentences, the
  settled quota and the keepalive. The unit tests beside the setting, the service and the stream gate cover the rest.
- `go vet ./...` and `go test ./...` pass, as do the `tokenkit`, `relaykit` and `pluginkit`
  modules. The controller tests above pass under `-race`. `go test -race ./service` fails only in
  `TestReadPoolUsageReadsBothSidesForOneProvider`, a race inside that test that the base commit
  has too.
- Console: `typecheck`, `lint:check`, `format:check`, and the `system-settings`, `usage-logs` and
  `i18n` tests pass.
- 54 mutations of the relay loop, planner, stream gate, guard, chain, filter, billing and option
  checks each fail a named test. One is not caught: leaving the keepalive running while the
  headers are set is a race no test forces.
- `TestViolationStrikePolicy` passes on PostgreSQL 17.12 and 18.6, three runs each. On both, the
  base schema with 50 rows was migrated twice: every row kept, `forgiven_count` 0, and two lifts
  counted 2. MySQL was not run: no server on this machine.
- No live upstream was asked. The first enabled run on production is the first real refusal.
