package openai

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MiniMax-M4 and MiniMax-M3.1-Flash answer a request that turns thinking off
// with a 400, whichever field and protocol it arrives in.
func TestAdaptiveOnlyModelsRunAtLowWhenThinkingIsOff(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		format     types.RelayFormat
		model      string
		controls   string
		want       string
		wantEffort string
	}{
		{"chat effort none", types.RelayFormatOpenAI, "MiniMax-M4", `"reasoning_effort":"none"`, `"reasoning_effort":"low"`, "low"},
		{"chat effort none, flash", types.RelayFormatOpenAI, "MiniMax-M3.1-Flash", `"reasoning_effort":"none"`, `"reasoning_effort":"low"`, "low"},
		{"chat thinking disabled", types.RelayFormatOpenAI, "MiniMax-M4", `"thinking":{"type":"disabled"}`, `"reasoning_effort":"low"`, "low"},
		{"chat enable_thinking false", types.RelayFormatOpenAI, "MiniMax-M4", `"enable_thinking":false`, `"reasoning_effort":"low"`, "low"},
		{"chat nested reasoning off", types.RelayFormatOpenAI, "MiniMax-M4", `"reasoning":{"enabled":false}`, `"reasoning_effort":"low"`, "low"},
		{"chat switch off beside an effort", types.RelayFormatOpenAI, "MiniMax-M4", `"thinking":{"type":"disabled"},"reasoning_effort":"high"`, `"reasoning_effort":"high"`, "high"},
		{"chat effort kept", types.RelayFormatOpenAI, "MiniMax-M4", `"reasoning_effort":"max"`, `"reasoning_effort":"max"`, "max"},
		{"chat thinking on kept", types.RelayFormatOpenAI, "MiniMax-M4", `"thinking":{"type":"adaptive"},"enable_thinking":true`, `"thinking":{"type":"adaptive"},"enable_thinking":true`, ""},
		{"chat without controls", types.RelayFormatOpenAI, "MiniMax-M4", ``, ``, ""},
		{"chat other model kept", types.RelayFormatOpenAI, "deepseek-flash", `"thinking":{"type":"disabled"},"reasoning_effort":"none"`, `"thinking":{"type":"disabled"},"reasoning_effort":"none"`, "none"},
		{"claude thinking disabled", types.RelayFormatClaude, "MiniMax-M4", `"thinking":{"type":"disabled"}`, `"reasoning_effort":"low"`, "low"},
		{"responses effort none", types.RelayFormatOpenAIResponses, "MiniMax-M4", `"reasoning":{"effort":"none","summary":"auto"}`, `"reasoning":{"effort":"low","summary":"auto"}`, "low"},
		{"responses enable_thinking false", types.RelayFormatOpenAIResponses, "MiniMax-M4", `"enable_thinking":false`, `"reasoning":{"effort":"low"}`, "low"},
		{"responses effort kept", types.RelayFormatOpenAIResponses, "MiniMax-M4", `"reasoning":{"effort":"medium"}`, `"reasoning":{"effort":"medium"}`, "medium"},
		{"responses other model kept", types.RelayFormatOpenAIResponses, "gpt-6.3-astra", `"reasoning":{"effort":"none"}`, `"reasoning":{"effort":"none"}`, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"model":"` + tt.model + `"`
			if tt.controls != "" {
				body += "," + tt.controls
			}
			body += "}"
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/", nil)
			info := &relaycommon.RelayInfo{
				OriginModelName: tt.model,
				RelayFormat:     tt.format,
				ChannelMeta:     &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI, UpstreamModelName: tt.model},
			}

			var converted any
			var err error
			switch tt.format {
			case types.RelayFormatOpenAIResponses:
				var request dto.OpenAIResponsesRequest
				require.NoError(t, common.UnmarshalJsonStr(body, &request))
				converted, err = (&Adaptor{}).ConvertOpenAIResponsesRequest(c, info, request)
				// A retry on another channel starts from the client's request.
				if request.Reasoning != nil {
					assert.Contains(t, tt.controls, `"effort":"`+request.Reasoning.Effort+`"`)
				}
			case types.RelayFormatClaude:
				var request dto.ClaudeRequest
				require.NoError(t, common.UnmarshalJsonStr(body, &request))
				converted, err = (&Adaptor{}).ConvertClaudeRequest(c, info, &request)
			default:
				var request dto.GeneralOpenAIRequest
				require.NoError(t, common.UnmarshalJsonStr(body, &request))
				converted, err = (&Adaptor{}).ConvertOpenAIRequest(c, info, &request)
			}
			require.NoError(t, err)

			encoded, err := common.Marshal(converted)
			require.NoError(t, err)
			var sent map[string]any
			require.NoError(t, common.Unmarshal(encoded, &sent))
			got := map[string]any{}
			for _, field := range []string{"reasoning_effort", "reasoning", "thinking", "enable_thinking"} {
				if value, ok := sent[field]; ok {
					got[field] = value
				}
			}
			want := map[string]any{}
			require.NoError(t, common.UnmarshalJsonStr("{"+tt.want+"}", &want))
			assert.Equal(t, want, got)
			assert.Equal(t, tt.wantEffort, info.ReasoningEffort)
		})
	}
}
