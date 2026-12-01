# Agent Note: Route GLM chat web search through the Responses API

Status: implemented

## Problem

Group GLM（官Key）(channel 20, a generic OpenAI-compatible channel pointing at a reseller
that is itself a New API) cannot search for Chat Completions requests, and a search that
did reach upstream was never billed.

- `/v1/chat/completions` at the reseller ignores `web_search_options`: no search runs and
  the model answers that it cannot browse. The Zhipu-native
  `{"type":"web_search","web_search":{...}}` tool does not survive the reseller either; it
  arrives without the `web_search` object and upstream rejects it with
  `tools[0].web_search 不能为空`.
- `/v1/responses` with `tools:[{"type":"web_search"}]` searches correctly on `glm-5.3`,
  `glm-5.3-flash` and `glm-5.3-flashx`. `glm-5.3-prime` is not usable: its Responses
  endpoint fails with `Missing required parameter: 'workspaceid'`.
- The relay already converts chat `web_search_options` into that Responses tool, but the
  only way onto that path was converting every request on the channel, which would move
  all GLM chat traffic onto Responses.
- The three chat-via-Responses handlers (`OaiResponsesToChatHandler`,
  `OaiResponsesToChatBufferedStreamHandler`, `OaiResponsesToChatStreamHandler`) counted no
  tool calls, so even a converted search paid no per-search surcharge
  (`web_search`: $10 per 1,000 calls × group ratio).

## Decision

- **A request-aware policy field.** `ChatCompletionsToResponsesPolicy` gains
  `web_search_model_patterns` (Go: `WebSearchModelPatterns []string
  json:"web_search_model_patterns,omitempty"`). On the policy's channels a Chat Completions
  request for a matching model converts only when it carries `web_search_options`;
  `model_patterns` still converts every request for its models. Both lists use the same
  regexes and the same compiled-pattern cache.
- **One decision function.** `service.ShouldChatCompletionsUseResponsesPolicy(policy,
  channelID int, channelType int, model string, webSearch bool) bool` returns true when
  the channel is enabled and `model_patterns` matches, or when `webSearch` is set and
  `web_search_model_patterns` matches. `compatible_handler.go` passes
  `request.WebSearchOptions != nil`. `claude_handler.go` passes `false`, so Messages keeps
  converting on `model_patterns` alone.
- **Only web-search requests convert.** Everything else on these GLM models stays on its
  native Chat Completions path, which is the path the reseller serves best. The production
  pattern lists only the models whose Responses endpoint works (`glm-5.3`,
  `glm-5.3-flash`, `glm-5.3-flashx`); `glm-5.3-prime` is left out because its Responses
  endpoint requires a `workspaceid` the reseller does not send.
- **Billing is the native Responses billing.** `service.CountResponsesBillableToolCall`
  is now the one switch for `web_search_call` / `file_search_call` / `function_call` and
  is shared by the native handler, `ResponsesUsageAccumulator` and the three chat handlers.
  Non-stream bodies count their `output` items; streams count `response.output_item.done`
  once per item; the buffered handler applies its counts and a terminal event's vendor
  counts (`info.ApplyVendorToolUsage`) only once the whole body is ready to be written, so
  an aborted read bills nothing; vendor counts replace the item counts, as in the native
  accumulator. `IsResponsesTerminalEvent` is shared with the accumulator so both agree on
  which events settle.
- **The converted request declares its tools.** `textRequestViaResponses` calls
  `info.DeclareBuiltInTools(responsesReq.GetToolsMap())` after conversion, the same
  declaration `GenRelayInfoResponses` makes for native Responses. A converted search
  therefore bills under `web_search` (the tool the request declares) instead of the
  `web_search_preview` fallback its absent declaration would have produced.

## Alternatives considered

- **Convert every GLM chat request.** That moves all chat traffic (and every failure mode
  of the Responses endpoint) onto Responses for no benefit, and `glm-5.3-prime` would
  break outright.
- **Send the Zhipu-native web search tool through chat.** The reseller strips the
  `web_search` object and upstream rejects the tool.
- **Bill in `PostTextConsumeQuota` only.** That function sees no tool-call facts; counting
  has to happen where the Responses output and stream events are read.

## Consequences

- A GLM chat request that asks for web search now searches through Responses and pays the
  per-search surcharge. Requests without `web_search_options` are unchanged.
- Messages conversion is unchanged: no `web_search_options` exists there, so the new
  patterns never apply.
- The option stays a raw JSON string in the console, so `web_search_model_patterns`
  survives console edits of the policy.

## Verification

- `TestShouldChatCompletionsUseResponsesWebSearchPatterns`,
  `TestShouldChatCompletionsUseResponsesModelPatternsConvertEveryRequest` and
  `TestShouldChatCompletionsUseResponsesChannelScope` pin the decision.
- `TestChatCompletionsWebSearchOptionsConvertToResponsesTool` pins the premise the
  decision depends on: the conversion registry turns `web_search_options` into exactly
  one `{"type":"web_search"}` tool carrying its `search_context_size`, which is also the
  key billing then declares.
- `TestOaiResponsesToChatHandlerCountsWebSearchCalls`,
  `TestOaiResponsesToChatStreamHandlerCountsWebSearchCallsOncePerItem`,
  `TestOaiResponsesToChatBufferedStreamHandlerCountsWebSearchCalls` and
  `TestOaiResponsesToChatStreamHandlerAppliesVendorToolCounts` pin the billing, including
  a terminal event repeating the items (still one count each) and vendor counts replacing
  item counts.
- `go build ./...` and `go vet` on the touched packages pass with the `web/dist`
  placeholder CI uses. `go test` passes for `./setting/model_setting/ ./service/ ./relay/
  ./relay/common/ ./relay/channel/openai/`; the only failures are the two
  `TestUpstreamAddressesMaskOnlyConfiguredAddresses` subtests that expect a masked DNS
  error and see this shell's `HTTP_PROXY` host instead (they pass with the proxy variables
  unset).
