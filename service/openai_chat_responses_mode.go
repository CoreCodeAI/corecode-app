package service

import (
	"sync"

	"github.com/MoeForge/moego/regexp"
	"github.com/QuantumNous/new-api/setting/model_setting"
)

// Chat→Responses upgrade policy is host routing logic (it decides *whether*
// to convert, reading host settings), so it lives here, not in relayconvert.

var chatResponsesRegexCache sync.Map // map[string]*regexp.Regexp

func matchAnyModelPattern(patterns []string, model string) bool {
	if len(patterns) == 0 || model == "" {
		return false
	}
	for _, pattern := range patterns {
		if pattern == "" {
			continue
		}
		re, ok := chatResponsesRegexCache.Load(pattern)
		if !ok {
			compiled, err := regexp.Compile(pattern)
			if err != nil {
				// Treat invalid patterns as non-matching to avoid breaking runtime traffic.
				continue
			}
			re = compiled
			chatResponsesRegexCache.Store(pattern, re)
		}
		if re.(*regexp.Regexp).MatchString(model) {
			return true
		}
	}
	return false
}

// ShouldChatCompletionsUseResponsesPolicy decides whether one request is
// relayed through Responses. webSearch reports whether the request asks for
// hosted web search: ModelPatterns converts either way, while
// WebSearchModelPatterns converts only such requests.
func ShouldChatCompletionsUseResponsesPolicy(policy model_setting.ChatCompletionsToResponsesPolicy, channelID int, channelType int, model string, webSearch bool) bool {
	if !policy.IsChannelEnabled(channelID, channelType) {
		return false
	}
	if matchAnyModelPattern(policy.ModelPatterns, model) {
		return true
	}
	return webSearch && matchAnyModelPattern(policy.WebSearchModelPatterns, model)
}

func ShouldChatCompletionsUseResponsesGlobal(channelID int, channelType int, model string, webSearch bool) bool {
	return ShouldChatCompletionsUseResponsesPolicy(
		model_setting.GetGlobalSettings().ChatCompletionsToResponsesPolicy,
		channelID,
		channelType,
		model,
		webSearch,
	)
}
