package openai

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	kitreasoning "github.com/QuantumNous/new-api/relaykit/relayconvert/reasoning"
)

// requiresAdaptiveThinking reports whether the upstream refuses to run the
// model with thinking off: `requires adaptive thinking; reasoning effort none
// is not allowed (2013)`.
func requiresAdaptiveThinking(modelName string) bool {
	switch strings.ToLower(modelName) {
	case "minimax-m4", "minimax-m3.1-flash":
		return true
	default:
		return false
	}
}

// keepChatThinkingOn replaces a chat request's "thinking off" with effort low
// for a model that refuses it. An effort the request names is kept.
func keepChatThinkingOn(info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) {
	if !requiresAdaptiveThinking(info.UpstreamModelName) {
		return
	}
	disabled := request.ReasoningEffort == string(kitreasoning.EffortNone)
	var thinking dto.Thinking
	if len(request.THINKING) > 0 && common.Unmarshal(request.THINKING, &thinking) == nil && thinking.Type == "disabled" {
		request.THINKING = nil
		disabled = true
	}
	if string(request.EnableThinking) == "false" {
		request.EnableThinking = nil
		disabled = true
	}
	if !disabled {
		return
	}
	if request.ReasoningEffort == "" || request.ReasoningEffort == string(kitreasoning.EffortNone) {
		request.ReasoningEffort = string(kitreasoning.EffortLow)
	}
	info.SetReasoningEffort(request.ReasoningEffort)
}

// keepResponsesThinkingOn is keepChatThinkingOn for a Responses request. It
// copies Reasoning, which the request shares with the client's original.
func keepResponsesThinkingOn(info *relaycommon.RelayInfo, request *dto.OpenAIResponsesRequest) {
	if info == nil || !requiresAdaptiveThinking(request.Model) {
		return
	}
	var reasoning dto.Reasoning
	if request.Reasoning != nil {
		reasoning = *request.Reasoning
	}
	disabled := reasoning.Effort == string(kitreasoning.EffortNone)
	if string(request.EnableThinking) == "false" {
		request.EnableThinking = nil
		disabled = true
	}
	if !disabled {
		return
	}
	if reasoning.Effort == "" || reasoning.Effort == string(kitreasoning.EffortNone) {
		reasoning.Effort = string(kitreasoning.EffortLow)
	}
	request.Reasoning = &reasoning
	info.SetReasoningEffort(reasoning.Effort)
}
