package reasoning

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Opus 5.6 and Sonnet 5.6 answer both "disabled" and "between_tools" with a
// 400, so a request to turn thinking off runs adaptive at the lowest effort.
func TestRenderClaudeKeepsThinkingOnForClaude56(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		for name, intent := range map[string]Intent{
			"disabled":    {Mode: ModeDisabled},
			"effort none": {Mode: ModeEnabled, Effort: EffortNone},
		} {
			t.Run(model+" "+name, func(t *testing.T) {
				render, err := RenderClaude(model, intent, nil, 0)
				require.NoError(t, err)
				require.NotNil(t, render.Thinking)
				assert.Equal(t, "adaptive", render.Thinking.Type)
				assert.Equal(t, EffortLow, render.OutputEffort)
				assert.True(t, render.ClearSampling)
			})
		}
		assert.Equal(t, EffortMedium, ClaudeDefaultEffort(model))
		assert.True(t, ClaudeRejectsManualThinking(model))
	}

	render, err := RenderClaude("claude-sonnet-5-5", Intent{Mode: ModeDisabled}, nil, 0)
	require.NoError(t, err)
	assert.Equal(t, "between_tools", render.Thinking.Type)
	assert.Equal(t, EffortHigh, ClaudeDefaultEffort("claude-sonnet-5-5"))
}
