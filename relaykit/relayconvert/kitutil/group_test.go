package kitutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMaskGroupName(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"a distributor answer": {
			in:   "No available channel for model claude-opus-5-5 under group Claude 真0注入开透传-可蒸馏-特殊 (distributor)",
			want: "No available channel for model claude-opus-5-5 (distributor)",
		},
		"a retry answer": {
			in:   "No available channel for model gpt-4o-mini under group welfare (retry)",
			want: "No available channel for model gpt-4o-mini (retry)",
		},
		"a task plugin answer": {
			in:   "No available channel for model task-model under group vip: the model is claimed by a task plugin, which has no enabled channel serving it (distributor)",
			want: "No available channel for model task-model: the model is claimed by a task plugin, which has no enabled channel serving it (distributor)",
		},
		"an answer carrying the request id": {
			in:   "No available channel for model m under group g (distributor) (request id: 202612160828263046656638268d9d6T8jHeWL8)",
			want: "No available channel for model m (distributor) (request id: 202612160828263046656638268d9d6T8jHeWL8)",
		},
		"an answer without a marker": {
			in:   "No available channel for model claude-opus-5-5 under group Claude 真0注入开透传-可蒸馏-特殊",
			want: "No available channel for model claude-opus-5-5",
		},
		"a simplified Chinese answer": {
			in:   "分组 Claude 真0注入开透传-可蒸馏-特殊 下模型 claude-opus-5-5 无可用渠道（distributor）",
			want: "模型 claude-opus-5-5 无可用渠道（distributor）",
		},
		"a traditional Chinese answer": {
			in:   "分組 Claude 真0注入开透传-可蒸馏-特殊 下模型 claude-opus-5-5 無可用管道（distributor）",
			want: "模型 claude-opus-5-5 無可用管道（distributor）",
		},
		"upstream new-api's older Chinese answer": {
			in:   "当前分组 Claude Max-特殊 下对于模型 claude-opus-5-5 无可用渠道（request id: abc）",
			want: "当前对于模型 claude-opus-5-5 无可用渠道（request id: abc）",
		},
		"a message naming no group": {
			in:   "overloaded",
			want: "overloaded",
		},
		"an upstream's own words": {
			in:   "Invalid `signature` in `thinking` block",
			want: "Invalid `signature` in `thinking` block",
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, MaskGroupName(tc.in))
		})
	}
}
