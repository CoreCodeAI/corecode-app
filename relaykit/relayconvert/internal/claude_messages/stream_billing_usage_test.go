package claudemessages

import (
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMessageStartZeroOutputSidecarRemainsRefreshable(t *testing.T) {
	t.Parallel()

	info := &ClaudeResponseInfo{Usage: &dto.Usage{}}
	ok := FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type: "message_start",
		Message: &dto.ClaudeMediaMessage{
			Id:    "msg_1",
			Model: "claude-test",
			Usage: &dto.ClaudeUsage{
				InputTokens:  10,
				OutputTokens: 0,
				BillingUsage: dto.NewClaudeMessagesBillingUsage(&dto.ClaudeUsage{
					InputTokens:  10,
					OutputTokens: 0,
				}),
			},
		},
	}, nil, info)
	require.True(t, ok)

	ok = FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type: "message_delta",
		Usage: &dto.ClaudeUsage{
			OutputTokens: 42,
		},
	}, nil, info)
	require.True(t, ok)
	require.NotNil(t, info.Usage.BillingUsage)
	require.NotNil(t, info.Usage.BillingUsage.ClaudeUsage)
	assert.Equal(t, 42, info.Usage.BillingUsage.ClaudeUsage.OutputTokens)
}

func TestTerminalSidecarRemainsAuthoritativeAgainstFinalize(t *testing.T) {
	t.Parallel()

	info := &ClaudeResponseInfo{Usage: &dto.Usage{}}
	ok := FormatClaudeResponseInfo(&dto.ClaudeResponse{
		Type: "message_delta",
		Usage: &dto.ClaudeUsage{
			InputTokens:  10,
			OutputTokens: 7,
			BillingUsage: dto.NewClaudeMessagesBillingUsage(&dto.ClaudeUsage{
				InputTokens:  10,
				OutputTokens: 7,
			}),
		},
	}, nil, info)
	require.True(t, ok)
	require.NotNil(t, info.Usage.BillingUsage)
	require.NotNil(t, info.Usage.BillingUsage.ClaudeUsage)

	info.Usage.CompletionTokens = 99
	FinalizeClaudeStreamBillingUsage(info)
	assert.Equal(t, 7, info.Usage.BillingUsage.ClaudeUsage.OutputTokens)
}

// message_start counts output before there is any, so the count alone cannot
// tell a refusal before any output from one partway through.
func TestRefusalBeforeOutputCountsNoOutput(t *testing.T) {
	t.Parallel()

	refusal, endTurn := "refusal", "end_turn"
	for name, test := range map[string]struct {
		opening    int
		content    bool
		stopReason string
		final      int
		want       int
	}{
		"final count of zero":           {opening: 1, stopReason: refusal, final: 0, want: 0},
		"final count as at the opening": {opening: 2, stopReason: refusal, final: 2, want: 0},
		"output kept back upstream":     {opening: 1, stopReason: refusal, final: 298, want: 298},
		"partway without a final count": {opening: 1, content: true, stopReason: refusal, final: 0, want: 1},
		"partway":                       {opening: 1, content: true, stopReason: refusal, final: 21, want: 21},
		"no refusal":                    {opening: 1, stopReason: endTurn, final: 0, want: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			info := &ClaudeResponseInfo{Usage: &dto.Usage{}}
			FormatClaudeResponseInfo(&dto.ClaudeResponse{
				Type:    "message_start",
				Message: &dto.ClaudeMediaMessage{Usage: &dto.ClaudeUsage{InputTokens: 10, OutputTokens: test.opening}},
			}, nil, info)
			if test.content {
				FormatClaudeResponseInfo(&dto.ClaudeResponse{Type: "content_block_start", ContentBlock: &dto.ClaudeMediaMessage{Type: "thinking"}}, nil, info)
			}
			FormatClaudeResponseInfo(&dto.ClaudeResponse{
				Type:  "message_delta",
				Delta: &dto.ClaudeMediaMessage{StopReason: &test.stopReason},
				Usage: &dto.ClaudeUsage{OutputTokens: test.final},
			}, nil, info)
			FinalizeClaudeStreamBillingUsage(info)

			assert.Equal(t, test.want, info.Usage.CompletionTokens)
			require.NotNil(t, info.Usage.BillingUsage)
			assert.Equal(t, test.want, info.Usage.BillingUsage.ClaudeUsage.OutputTokens, "the billed count follows")
		})
	}
}
