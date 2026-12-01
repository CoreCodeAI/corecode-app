package service

import (
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/setting/model_setting"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChatCompletionsWebSearchOptionsConvertToResponsesTool(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(nil)
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "glm-5.3-flashx"},
		RelayFormat: types.RelayFormatOpenAI,
	}
	req := &dto.GeneralOpenAIRequest{
		Model:            "glm-5.3-flashx",
		WebSearchOptions: &dto.WebSearchOptions{SearchContextSize: "high"},
		Messages:         []dto.Message{{Role: "user", Content: "hi"}},
	}

	result, err := ConvertRequest(c, info, types.RelayFormatOpenAIResponses, req)
	require.NoError(t, err)
	converted, ok := result.Value.(*dto.OpenAIResponsesRequest)
	require.True(t, ok, "converted request is %T", result.Value)

	tools := converted.GetToolsMap()
	require.Len(t, tools, 1, "web_search_options turns into exactly the hosted web search tool")
	assert.Equal(t, dto.BuildInToolWebSearch, tools[0]["type"])
	assert.Equal(t, "high", tools[0]["search_context_size"])
}

func TestShouldChatCompletionsUseResponsesWebSearchPatterns(t *testing.T) {
	policy := model_setting.ChatCompletionsToResponsesPolicy{
		Enabled:                true,
		AllChannels:            true,
		WebSearchModelPatterns: []string{`^glm-5\.3-flashx$`},
	}

	assert.True(t, ShouldChatCompletionsUseResponsesPolicy(policy, 20, 1, "glm-5.3-flashx", true),
		"a web-search request for a web-search model converts")
	assert.False(t, ShouldChatCompletionsUseResponsesPolicy(policy, 20, 1, "glm-5.3-flashx", false),
		"the same model without web search stays on its native chat path")
	assert.False(t, ShouldChatCompletionsUseResponsesPolicy(policy, 20, 1, "glm-5.3", true),
		"a model outside the web-search patterns is untouched")

	policy.Enabled = false
	assert.False(t, ShouldChatCompletionsUseResponsesPolicy(policy, 20, 1, "glm-5.3-flashx", true),
		"a disabled policy converts nothing")
}

func TestShouldChatCompletionsUseResponsesModelPatternsConvertEveryRequest(t *testing.T) {
	policy := model_setting.ChatCompletionsToResponsesPolicy{
		Enabled:                true,
		AllChannels:            true,
		ModelPatterns:          []string{`^gpt-6-astra$`},
		WebSearchModelPatterns: []string{`^glm-`},
	}

	assert.True(t, ShouldChatCompletionsUseResponsesPolicy(policy, 7, 1, "gpt-6-astra", false),
		"model_patterns still converts plain chat traffic")
	assert.True(t, ShouldChatCompletionsUseResponsesPolicy(policy, 7, 1, "gpt-6-astra", true))
	assert.True(t, ShouldChatCompletionsUseResponsesPolicy(policy, 7, 1, "glm-5.3", true))
	assert.False(t, ShouldChatCompletionsUseResponsesPolicy(policy, 7, 1, "glm-5.3", false),
		"web_search_model_patterns converts only requests asking for web search")
}

func TestShouldChatCompletionsUseResponsesChannelScope(t *testing.T) {
	policy := model_setting.ChatCompletionsToResponsesPolicy{
		Enabled:                true,
		ChannelIDs:             []int{20},
		WebSearchModelPatterns: []string{`^glm-`},
	}

	assert.True(t, ShouldChatCompletionsUseResponsesPolicy(policy, 20, 1, "glm-5.3-flashx", true))
	assert.False(t, ShouldChatCompletionsUseResponsesPolicy(policy, 21, 1, "glm-5.3-flashx", true),
		"channels outside the policy are untouched")
}
