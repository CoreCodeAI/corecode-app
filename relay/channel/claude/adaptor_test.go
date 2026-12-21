package claude

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertClaudeRequestTreatsZeroMaxTokensAsUnset(t *testing.T) {
	zero := uint(0)
	req := &dto.ClaudeRequest{
		Model:     "claude-sonnet-4-5",
		MaxTokens: &zero,
		Messages: []dto.ClaudeMessage{
			{Role: "user", Content: "hello"},
		},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "claude-sonnet-4-5",
		},
	}

	out, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, req)
	require.NoError(t, err)
	converted, ok := out.(*dto.ClaudeRequest)
	require.True(t, ok)
	require.NotNil(t, converted.MaxTokens)
	assert.Equal(t, uint(model_setting.GetClaudeSettings().GetDefaultMaxTokens(req.Model)), *converted.MaxTokens)
}

func TestConvertClaudeRequestPreservesNativeClaudeCodeThinking(t *testing.T) {
	budget := 10000
	maxTokens := uint(20000)
	temperature := 0.7
	topP := 0.9
	req := &dto.ClaudeRequest{
		Model:        "claude-opus-4-8",
		MaxTokens:    &maxTokens,
		Temperature:  &temperature,
		TopP:         &topP,
		Thinking:     &dto.Thinking{Type: "enabled", BudgetTokens: &budget},
		OutputConfig: []byte(`{"effort":"high"}`),
		Messages: []dto.ClaudeMessage{
			{Role: "user", Content: "hello"},
		},
	}
	info := &relaycommon.RelayInfo{
		OriginModelName: req.Model,
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: req.Model,
		},
	}

	out, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, req)
	require.NoError(t, err)
	converted, ok := out.(*dto.ClaudeRequest)
	require.True(t, ok)
	require.NotNil(t, converted.Thinking)
	assert.Equal(t, "enabled", converted.Thinking.Type)
	require.NotNil(t, converted.Thinking.BudgetTokens)
	assert.Equal(t, budget, *converted.Thinking.BudgetTokens)
	assert.Equal(t, temperature, *converted.Temperature)
	assert.Equal(t, topP, *converted.TopP)
	assert.JSONEq(t, `{"effort":"high"}`, string(converted.OutputConfig))
	assert.Empty(t, info.ConversionDiagnostics())
}

// The 5.5 and 5.6 Opus and Sonnet refuse thinking.type "enabled" on every upstream,
// so a native request carrying it is rendered as adaptive instead of being
// forwarded to a certain 400. The budget picks the effort unless the request
// already names one.
func TestConvertClaudeRequestRendersManualThinkingAsAdaptiveWhereRefused(t *testing.T) {
	cases := []struct {
		name         string
		model        string
		budget       int
		outputConfig string
		wantEffort   string
	}{
		{name: "opus 5.5 budget picks effort", model: "claude-opus-5-5", budget: 4096, wantEffort: "medium"},
		{name: "opus 5.5 large budget", model: "claude-opus-5-5", budget: 32000, wantEffort: "high"},
		{name: "client effort wins", model: "claude-opus-5-5", budget: 1024, outputConfig: `{"effort":"xhigh"}`, wantEffort: "xhigh"},
		{name: "sonnet 5.5", model: "claude-sonnet-5-5", budget: 512, wantEffort: "low"},
		{name: "opus 5.6", model: "claude-opus-5-6", budget: 4096, wantEffort: "medium"},
		{name: "sonnet 5.6", model: "claude-sonnet-5-6", budget: 512, wantEffort: "low"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			budget := tc.budget
			maxTokens := uint(64000)
			temperature := 1.0
			req := &dto.ClaudeRequest{
				Model:       tc.model,
				MaxTokens:   &maxTokens,
				Temperature: &temperature,
				Thinking: &dto.Thinking{
					Type:         "enabled",
					BudgetTokens: &budget,
					BlockBinding: json.RawMessage(`{"prefix_mismatch_behavior":"drop_block"}`),
				},
				Messages: []dto.ClaudeMessage{{Role: "user", Content: "hello"}},
			}
			if tc.outputConfig != "" {
				req.OutputConfig = []byte(tc.outputConfig)
			}
			info := &relaycommon.RelayInfo{
				OriginModelName: req.Model,
				Request:         req,
				ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: req.Model},
			}

			out, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, req)
			require.NoError(t, err)
			encoded, err := common.Marshal(out)
			require.NoError(t, err)
			var upstream map[string]any
			require.NoError(t, common.Unmarshal(encoded, &upstream))

			assert.Equal(t, map[string]any{
				"type":          "adaptive",
				"block_binding": map[string]any{"prefix_mismatch_behavior": "drop_block"},
			}, upstream["thinking"])
			assert.Equal(t, map[string]any{"effort": tc.wantEffort}, upstream["output_config"])
			assert.NotContains(t, upstream, "temperature")
			assert.EqualValues(t, maxTokens, upstream["max_tokens"])
			codes := make([]string, 0)
			for _, d := range info.ConversionDiagnostics() {
				codes = append(codes, d.Code)
			}
			assert.Contains(t, codes, "claude_budget_to_adaptive")
		})
	}
}

// The same models refuse thinking.type "disabled"; Sonnet 5.5 has between_tools
// in its place. A model that takes "disabled" gets it unchanged.
func TestConvertClaudeRequestRendersDisabledThinkingWhereRefused(t *testing.T) {
	for model, want := range map[string]string{
		"claude-opus-5-6":   `{"thinking":{"type":"adaptive"},"output_config":{"effort":"low"}}`,
		"claude-sonnet-5-6": `{"thinking":{"type":"adaptive"},"output_config":{"effort":"low"}}`,
		"claude-opus-5-5":   `{"thinking":{"type":"adaptive"},"output_config":{"effort":"low"}}`,
		"claude-sonnet-5-5": `{"thinking":{"type":"between_tools"}}`,
		"claude-opus-5":     `{"thinking":{"type":"disabled"}}`,
	} {
		t.Run(model, func(t *testing.T) {
			req := &dto.ClaudeRequest{
				Model:    model,
				Thinking: &dto.Thinking{Type: "disabled"},
				Messages: []dto.ClaudeMessage{{Role: "user", Content: "hello"}},
			}
			info := &relaycommon.RelayInfo{
				OriginModelName: model,
				Request:         req,
				ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: model},
			}
			out, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, req)
			require.NoError(t, err)
			encoded, err := common.Marshal(out)
			require.NoError(t, err)
			var upstream struct {
				Thinking     json.RawMessage `json:"thinking,omitempty"`
				OutputConfig json.RawMessage `json:"output_config,omitempty"`
			}
			require.NoError(t, common.Unmarshal(encoded, &upstream))
			got, err := common.Marshal(upstream)
			require.NoError(t, err)
			assert.JSONEq(t, want, string(got))
		})
	}
}

// A model mapping can send a refused model under another name; the origin
// model still decides.
func TestConvertClaudeRequestRendersManualThinkingAsAdaptiveForMappedModel(t *testing.T) {
	budget := 10000
	req := &dto.ClaudeRequest{
		Model:    "opus-latest",
		Thinking: &dto.Thinking{Type: "enabled", BudgetTokens: &budget},
		Messages: []dto.ClaudeMessage{{Role: "user", Content: "hello"}},
	}
	info := &relaycommon.RelayInfo{
		OriginModelName: "claude-opus-5-5",
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: req.Model},
	}

	out, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, req)
	require.NoError(t, err)
	converted := out.(*dto.ClaudeRequest)
	require.NotNil(t, converted.Thinking)
	assert.Equal(t, "adaptive", converted.Thinking.Type)
	assert.Nil(t, converted.Thinking.BudgetTokens)
	assert.Equal(t, "opus-latest", converted.Model)
}

// Adaptive thinking and models that still take the manual form keep the
// native passthrough byte for byte.
func TestConvertClaudeRequestKeepsNativeThinkingWhereAccepted(t *testing.T) {
	temperature := 0.5
	adaptive := &dto.ClaudeRequest{
		Model:        "claude-opus-5-5",
		Temperature:  &temperature,
		Thinking:     &dto.Thinking{Type: "adaptive"},
		OutputConfig: []byte(`{"effort":"max"}`),
		Messages:     []dto.ClaudeMessage{{Role: "user", Content: "hello"}},
	}
	info := &relaycommon.RelayInfo{
		OriginModelName: adaptive.Model,
		ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: adaptive.Model},
	}
	out, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, adaptive)
	require.NoError(t, err)
	converted := out.(*dto.ClaudeRequest)
	assert.Equal(t, "adaptive", converted.Thinking.Type)
	assert.JSONEq(t, `{"effort":"max"}`, string(converted.OutputConfig))
	require.NotNil(t, converted.Temperature)
	assert.Empty(t, info.ConversionDiagnostics())

	for _, model := range []string{"claude-opus-5", "claude-sonnet-5", "claude-opus-4-7"} {
		budget := 2048
		req := &dto.ClaudeRequest{
			Model:    model,
			Thinking: &dto.Thinking{Type: "enabled", BudgetTokens: &budget},
			Messages: []dto.ClaudeMessage{{Role: "user", Content: "hello"}},
		}
		info := &relaycommon.RelayInfo{
			OriginModelName: model,
			ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: model},
		}
		out, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, req)
		require.NoError(t, err, model)
		converted := out.(*dto.ClaudeRequest)
		assert.Equal(t, "enabled", converted.Thinking.Type, model)
		require.NotNil(t, converted.Thinking.BudgetTokens, model)
		assert.Equal(t, budget, *converted.Thinking.BudgetTokens, model)
	}
}

func TestConvertClaudeRequestPreservesMessageOutputConfig(t *testing.T) {
	body := `{"model":"claude-opus-5-5","max_tokens":64,"output_config":{"effort":"medium"},"messages":[` +
		`{"role":"user","content":"summary"},` +
		`{"role":"system","content":[],"output_config":{"effort":"high"}},` +
		`{"role":"assistant","content":"done"}]}`
	var req dto.ClaudeRequest
	require.NoError(t, common.UnmarshalJsonStr(body, &req))
	info := &relaycommon.RelayInfo{
		OriginModelName: req.Model,
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: req.Model,
		},
	}

	out, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, &req)
	require.NoError(t, err)
	encoded, err := common.Marshal(out)
	require.NoError(t, err)

	var upstream struct {
		Messages []map[string]any `json:"messages"`
	}
	require.NoError(t, common.Unmarshal(encoded, &upstream))
	require.Len(t, upstream.Messages, 3)
	assert.Equal(t, map[string]any{"effort": "high"}, upstream.Messages[1]["output_config"])
	assert.NotContains(t, upstream.Messages[0], "output_config")
	assert.NotContains(t, upstream.Messages[2], "output_config")
}

func TestConvertClaudeRequestZeroMaxTokensStillRaisesThinkingBudget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	zero := uint(0)
	original := &dto.ClaudeRequest{
		Model:     "claude-3-7-sonnet-thinking",
		MaxTokens: &zero,
		Messages: []dto.ClaudeMessage{
			{Role: "user", Content: "hello"},
		},
	}
	info := &relaycommon.RelayInfo{
		OriginModelName: "claude-3-7-sonnet-thinking",
		Request:         original,
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "claude-3-7-sonnet-thinking",
		},
	}
	outbound, err := common.DeepCopy(original)
	require.NoError(t, err)
	require.NoError(t, helper.ModelMappedHelper(c, info, outbound))
	err = helper.ApplyReasoningModelSuffix(nil, info, outbound)
	require.NoError(t, err)

	out, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, outbound)
	require.NoError(t, err)
	converted, ok := out.(*dto.ClaudeRequest)
	require.True(t, ok)
	assert.Equal(t, "claude-3-7-sonnet", converted.Model)
	require.NotNil(t, converted.Thinking)
	require.NotNil(t, converted.MaxTokens)
	assert.Greater(t, *converted.MaxTokens, uint(1024))
}

func TestConvertClaudeRequestDoesNotOverwriteTrimmedUpstreamModelName(t *testing.T) {
	req := &dto.ClaudeRequest{
		Model: "claude-3-7-sonnet-thinking",
		Messages: []dto.ClaudeMessage{
			{Role: "user", Content: "hello"},
		},
	}
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "claude-3-7-sonnet",
		},
	}

	_, err := (&Adaptor{}).ConvertClaudeRequest(nil, info, req)
	require.NoError(t, err)
	assert.Equal(t, "claude-3-7-sonnet", info.UpstreamModelName)
}

func TestConvertClaudeRequestForwardsThinkingBlockBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name         string
		model        string
		thinking     string
		wantThinking string
	}{
		{
			name:         "native request keeps every thinking field",
			model:        "claude-opus-5-5",
			thinking:     `{"type":"adaptive","display":"summarized","block_binding":{"prefix_mismatch_behavior":"drop_block"},"future_field":{"a":1}}`,
			wantThinking: `{"type":"adaptive","display":"summarized","block_binding":{"prefix_mismatch_behavior":"drop_block"},"future_field":{"a":1}}`,
		},
		{
			name:         "effort suffix re-renders adaptive and keeps block_binding",
			model:        "claude-opus-5-5-high",
			thinking:     `{"type":"adaptive","block_binding":{"prefix_mismatch_behavior":"drop_block"}}`,
			wantThinking: `{"type":"adaptive","display":"summarized","block_binding":{"prefix_mismatch_behavior":"drop_block"}}`,
		},
		{
			name:         "suffix rendering between_tools does not carry block_binding",
			model:        "claude-sonnet-5-5-none",
			thinking:     `{"type":"adaptive","block_binding":{"prefix_mismatch_behavior":"drop_block"}}`,
			wantThinking: `{"type":"between_tools"}`,
		},
		{
			name:         "request without block_binding gets none",
			model:        "claude-opus-5-5-high",
			thinking:     `{"type":"adaptive"}`,
			wantThinking: `{"type":"adaptive","display":"summarized"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			body := `{"model":"` + tt.model + `","max_tokens":1024,"thinking":` + tt.thinking +
				`,"messages":[{"role":"user","content":"hi"}]}`
			var original dto.ClaudeRequest
			require.NoError(t, common.UnmarshalJsonStr(body, &original))
			info := &relaycommon.RelayInfo{
				OriginModelName: tt.model,
				Request:         &original,
				ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: tt.model},
			}
			// Same steps as the Claude handler before the adaptor converts.
			outbound, err := common.DeepCopy(&original)
			require.NoError(t, err)
			require.NoError(t, helper.ModelMappedHelper(c, info, outbound))
			require.NoError(t, helper.ApplyReasoningModelSuffix(nil, info, outbound))

			out, err := (&Adaptor{}).ConvertClaudeRequest(c, info, outbound)
			require.NoError(t, err)
			encoded, err := common.Marshal(out)
			require.NoError(t, err)
			var upstream struct {
				Thinking json.RawMessage `json:"thinking"`
			}
			require.NoError(t, common.Unmarshal(encoded, &upstream))
			assert.JSONEq(t, tt.wantThinking, string(upstream.Thinking))
		})
	}
}

func TestConvertClaudeRequestForwardsTheMessageThread(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// What Claude Code 2.1.318 sends with CLAUDE_CODE_TETHER_LIVE on: the first
	// turn creates the thread, the next sends only the tool result.
	for _, thread := range []string{
		`{"type":"create"}`,
		`{"type":"continue","previous_message_id":"msg_01AbC","future_field":1}`,
	} {
		t.Run(thread, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			body := `{"model":"claude-opus-5-5","max_tokens":1024,"stream":true,"thread":` + thread +
				`,"messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_01X","content":"hi"}]}]}`
			var original dto.ClaudeRequest
			require.NoError(t, common.UnmarshalJsonStr(body, &original))
			info := &relaycommon.RelayInfo{
				OriginModelName: "claude-opus-5-5",
				Request:         &original,
				ChannelMeta:     &relaycommon.ChannelMeta{UpstreamModelName: "claude-opus-5-5"},
			}
			outbound, err := common.DeepCopy(&original)
			require.NoError(t, err)
			require.NoError(t, helper.ModelMappedHelper(c, info, outbound))

			out, err := (&Adaptor{}).ConvertClaudeRequest(c, info, outbound)
			require.NoError(t, err)
			encoded, err := common.Marshal(out)
			require.NoError(t, err)
			encoded, err = relaycommon.RemoveDisabledFields(encoded, dto.ChannelOtherSettings{}, false)
			require.NoError(t, err)
			var upstream struct {
				Thread json.RawMessage `json:"thread"`
			}
			require.NoError(t, common.Unmarshal(encoded, &upstream))
			assert.JSONEq(t, thread, string(upstream.Thread))
		})
	}
}

func TestSetupRequestHeaderForwardsEveryAnthropicBetaValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	c.Request.Header.Add("anthropic-beta", "fast-mode-2026-02-01")
	c.Request.Header.Add("anthropic-beta", "thinking-binding-controls-2026-08-01")
	info := &relaycommon.RelayInfo{
		OriginModelName: "claude-opus-5-5",
		ChannelMeta:     &relaycommon.ChannelMeta{ApiKey: "sk-test"},
	}

	header := http.Header{}
	require.NoError(t, (&Adaptor{}).SetupRequestHeader(c, &header, info))
	assert.Equal(t, []string{"fast-mode-2026-02-01,thinking-binding-controls-2026-08-01"}, header.Values("anthropic-beta"))
}

func geminiToClaudeInfo() *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		OriginModelName: "claude-3-7-sonnet",
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "claude-3-7-sonnet",
		},
	}
}

func TestConvertGeminiRequestMapsSystemInstructionToolsAndMultimodal(t *testing.T) {
	req := &dto.GeminiChatRequest{
		Contents: []dto.GeminiChatContent{
			{
				Role: "user",
				Parts: []dto.GeminiPart{
					{Text: "What is in this image?"},
					{InlineData: &dto.GeminiInlineData{MimeType: "image/png", Data: "aGVsbG8="}},
				},
			},
		},
		SystemInstructions: &dto.GeminiChatContent{
			Parts: []dto.GeminiPart{{Text: "You are a helpful assistant."}},
		},
	}
	req.SetTools([]dto.GeminiChatTool{
		{
			FunctionDeclarations: []dto.FunctionRequest{
				{
					Name:        "lookup",
					Description: "Lookup data",
					Parameters:  json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`),
				},
			},
		},
	})

	out, err := (&Adaptor{}).ConvertGeminiRequest(nil, geminiToClaudeInfo(), req)
	require.NoError(t, err)
	converted, ok := out.(*dto.ClaudeRequest)
	require.True(t, ok)

	system := converted.ParseSystem()
	require.NotEmpty(t, system)
	assert.Contains(t, system[0].GetText(), "You are a helpful assistant.")
	require.NotEmpty(t, converted.Messages)
	assert.Equal(t, "user", converted.Messages[0].Role)

	blocks, parseErr := converted.Messages[0].ParseContent()
	require.NoError(t, parseErr)
	var foundImage bool
	for _, block := range blocks {
		if block.Type == "image" || (block.Source != nil && block.Source.Type == "base64") {
			foundImage = true
			break
		}
	}
	assert.True(t, foundImage)

	require.NotNil(t, converted.Tools)
	tools, err := common.Marshal(converted.Tools)
	require.NoError(t, err)
	assert.Contains(t, string(tools), `"lookup"`)
	require.NotNil(t, converted.MaxTokens)
	assert.Greater(t, *converted.MaxTokens, uint(0))
}

func TestConvertGeminiRequestThinkingConfigUsesReasoningIntent(t *testing.T) {
	budget := 1024
	maxTokens := uint(4096)
	req := &dto.GeminiChatRequest{
		Contents: []dto.GeminiChatContent{
			{Role: "user", Parts: []dto.GeminiPart{{Text: "think"}}},
		},
		GenerationConfig: dto.GeminiChatGenerationConfig{
			MaxOutputTokens: &maxTokens,
			ThinkingConfig:  &dto.GeminiThinkingConfig{ThinkingBudget: &budget},
		},
	}

	out, err := (&Adaptor{}).ConvertGeminiRequest(nil, geminiToClaudeInfo(), req)
	require.NoError(t, err)
	converted, ok := out.(*dto.ClaudeRequest)
	require.True(t, ok)
	require.NotNil(t, converted.Thinking)
	assert.Equal(t, "enabled", converted.Thinking.Type)
	require.NotNil(t, converted.Thinking.BudgetTokens)
	assert.Equal(t, 1024, *converted.Thinking.BudgetTokens)
}

func TestConvertGeminiRequestNilRequest(t *testing.T) {
	_, err := (&Adaptor{}).ConvertGeminiRequest(nil, geminiToClaudeInfo(), nil)
	require.Error(t, err)
}
