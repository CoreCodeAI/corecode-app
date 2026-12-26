package common

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestStripThinkingBlocksKeepsEverythingElseAsSent(t *testing.T) {
	const system = `"system":[{"type":"text","text":"You are Claude Code.","cache_control":{"type":"ephemeral"}}]`
	const tools = `"tools":[{"name":"Bash","input_schema":{"type":"object","properties":{"z":{},"a":{}}}}]`
	body := `{"model":"claude-fable-5-2",` + system + `,` + tools + `,"messages":[` +
		`{"role":"user","content":"hi"},` +
		`{"role":"assistant","content":[{"type":"thinking","thinking":"","signature":"sig-a"},{"type":"text","text":"ok"},{"type":"tool_use","id":"t1","name":"Bash","input":{"cmd":"ls"}}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"a.txt"}]},` +
		`{"role":"assistant","content":[{"type":"redacted_thinking","data":"enc"}]},` +
		`{"role":"user","content":[{"type":"text","text":"next"}]},` +
		`{"role":"assistant","content":[{"type":"text","text":"done"},{"type":"thinking","thinking":"x","signature":"sig-b"}]},` +
		`{"role":"user","content":"go on"}],"stream":true}`

	out, changed := StripThinkingBlocks([]byte(body))
	require.True(t, changed)
	require.True(t, gjson.ValidBytes(out), string(out))
	assert.NotContains(t, string(out), "thinking")
	assert.Contains(t, string(out), system, "system keeps its bytes and its breakpoint")
	assert.Contains(t, string(out), tools, "tools keep their bytes")

	messages := gjson.GetBytes(out, "messages").Array()
	require.Len(t, messages, 6, "the assistant turn holding only reasoning is dropped")
	assert.Equal(t, `[{"type":"text","text":"ok"},{"type":"tool_use","id":"t1","name":"Bash","input":{"cmd":"ls"}}]`, messages[1].Get("content").Raw)
	assert.Equal(t, "tool_result", messages[2].Get("content.0.type").String())
	assert.Equal(t, "next", messages[3].Get("content.0.text").String())
	assert.Equal(t, `[{"type":"text","text":"done"}]`, messages[4].Get("content").Raw)
	assert.True(t, gjson.GetBytes(out, "stream").Bool())
}

func TestStripThinkingBlocksLeavesABodyWithoutThemUntouched(t *testing.T) {
	for _, body := range []string{
		`{"messages":[{"role":"user","content":"thinking about a signature"},{"role":"assistant","content":[{"type":"text","text":"hi"}]}]}`,
		`{"messages":"not an array"}`,
		`{"input":"no messages"}`,
		strings.Repeat(" ", 3) + `{"messages":[]}`,
	} {
		out, changed := StripThinkingBlocks([]byte(body))
		assert.False(t, changed, body)
		assert.Equal(t, body, string(out))
	}
}

// The assistant turns after the last real prompt are a tool-use loop in
// progress; the API needs their thinking, so they keep it.
func TestStripThinkingBlocksKeepsTheTurnInProgress(t *testing.T) {
	body := `{"messages":[` +
		`{"role":"user","content":"first"},` +
		`{"role":"assistant","content":[{"type":"thinking","thinking":"","signature":"old"},{"type":"text","text":"a"}]},` +
		`{"role":"user","content":[{"type":"text","text":"second"}]},` +
		`{"role":"assistant","content":[{"type":"thinking","thinking":"","signature":"live"},{"type":"tool_use","id":"t1","name":"Bash","input":{}}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}]}`
	assert.Equal(t, 2, CurrentTurnStart(gjson.Parse(body).Get("messages")))
	out, changed := StripThinkingBlocks([]byte(body))
	require.True(t, changed)
	assert.NotContains(t, string(out), `"old"`)
	assert.Contains(t, string(out), `{"type":"thinking","thinking":"","signature":"live"}`)

	inProgressOnly := `{"messages":[{"role":"user","content":"go"},` +
		`{"role":"assistant","content":[{"type":"thinking","thinking":"","signature":"live"},{"type":"tool_use","id":"t1","name":"Bash","input":{}}]},` +
		`{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}]}`
	out, changed = StripThinkingBlocks([]byte(inProgressOnly))
	assert.False(t, changed)
	assert.Equal(t, inProgressOnly, string(out))
}

func TestTurnInProgressHasThinking(t *testing.T) {
	const thinking = `{"role":"assistant","content":[{"type":"thinking","thinking":"a","signature":"s"},{"type":"tool_use","id":"t","name":"Read","input":{}}]}`
	const result = `{"role":"user","content":[{"type":"tool_result","tool_use_id":"t","content":"ok"}]}`
	for name, tc := range map[string]struct {
		messages string
		want     bool
	}{
		"tool loop":            {`{"role":"user","content":"hi"},` + thinking + `,` + result, true},
		"redacted":             {`{"role":"user","content":"hi"},{"role":"assistant","content":[{"type":"redacted_thinking","data":"d"}]},` + result, true},
		"no real prompt":       {thinking + `,` + result, true},
		"new prompt":           {`{"role":"user","content":"hi"},` + thinking + `,` + result + `,{"role":"user","content":"go on"}`, false},
		"prompt with a result": {`{"role":"user","content":"hi"},` + thinking + `,{"role":"user","content":[{"type":"tool_result","tool_use_id":"t","content":"ok"},{"type":"text","text":"go on"}]}`, false},
		"loop without it":      {`{"role":"user","content":"hi"},{"role":"assistant","content":[{"type":"tool_use","id":"t","name":"Read","input":{}}]},` + result, false},
		"no messages":          {``, false},
	} {
		assert.Equal(t, tc.want, TurnInProgressHasThinking(gjson.Parse(`[`+tc.messages+`]`)), name)
	}
	assert.False(t, TurnInProgressHasThinking(gjson.Result{}))
}
