package common

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// The shape Claude Code 2.1.322 sends: breakpoints without ttl on the system
// prompt and the last message block, plus a tool whose input happens to carry
// a cache_control key and a tool_result with a breakpoint on a nested block.
const claudeCodeBody = `{"model":"claude-opus-5-5","max_tokens":128000,"stream":true,` +
	`"system":[{"type":"text","text":"billing header"},{"type":"text","text":"You are Claude Code.","cache_control":{"type":"ephemeral"}}],` +
	`"tools":[{"name":"Edit","input_schema":{"type":"object","properties":{"z_path":{"type":"string"},"a_text":{"type":"string"}}},"cache_control":{"type":"ephemeral"}}],` +
	`"messages":[` +
	`{"role":"user","content":"start"},` +
	`{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Edit","input":{"cache_control":{"type":"ephemeral"}}}]},` +
	`{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"text","text":"ok","cache_control":{"type":"ephemeral"}}]},` +
	`{"type":"text","text":"next","cache_control": { "type" : "ephemeral" }}]}]}`

func TestDefaultPromptCacheTTLFillsEveryBreakpointTheClientLeftWithout(t *testing.T) {
	out, changed := DefaultPromptCacheTTL([]byte(claudeCodeBody), "1h")
	require.True(t, changed)
	require.True(t, gjson.ValidBytes(out))

	for _, path := range []string{
		"system.1.cache_control",
		"tools.0.cache_control",
		"messages.2.content.0.content.0.cache_control",
		"messages.2.content.1.cache_control",
	} {
		assert.Equal(t, "1h", gjson.GetBytes(out, path+".ttl").String(), path)
		assert.Equal(t, "ephemeral", gjson.GetBytes(out, path+".type").String(), path)
	}
	assert.False(t, gjson.GetBytes(out, "messages.1.content.0.input.cache_control.ttl").Exists(),
		"a cache_control key inside tool input is conversation content")

	// Every other byte is the client's: removing the inserted fields gives
	// back the body as sent, with the tool schema's property order intact.
	assert.Equal(t, claudeCodeBody, strings.ReplaceAll(string(out), `,"ttl":"1h"`, ""))
}

func TestDefaultPromptCacheTTLLeavesTheBodyWhenTheClientChoseATTL(t *testing.T) {
	for _, ttl := range []string{"5m", "1h"} {
		// Only the last breakpoint carries the client's ttl; filling the
		// others could put a 1h breakpoint after a 5m one, which Anthropic
		// rejects.
		body := strings.Replace(claudeCodeBody, `"cache_control": { "type" : "ephemeral" }`,
			`"cache_control":{"type":"ephemeral","ttl":"`+ttl+`"}`, 1)
		require.NotEqual(t, claudeCodeBody, body)
		out, changed := DefaultPromptCacheTTL([]byte(body), "1h")
		assert.False(t, changed, ttl)
		assert.Equal(t, body, string(out), ttl)
	}
}

func TestDefaultPromptCacheTTLHandlesTopLevelAndEmptyBreakpoints(t *testing.T) {
	body := `{"model":"m","cache_control":{},"messages":[{"role":"user","content":"hi"}]}`
	out, changed := DefaultPromptCacheTTL([]byte(body), "1h")
	require.True(t, changed)
	assert.Equal(t, `{"model":"m","cache_control":{"ttl":"1h"},"messages":[{"role":"user","content":"hi"}]}`, string(out))
}

func TestDefaultPromptCacheTTLLeavesABodyWithoutBreakpoints(t *testing.T) {
	for _, body := range []string{
		`{"model":"m","messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`,
		`{"model":"m","messages":[{"role":"user","content":"hi","cache_control":{"type":"ephemeral"}}]}`,
		`[]`,
		`not json`,
	} {
		out, changed := DefaultPromptCacheTTL([]byte(body), "1h")
		assert.False(t, changed, body)
		assert.Equal(t, body, string(out), body)
	}
}

// PinPromptCacheTTL states the duration an upstream really keeps, overriding
// the client. Every breakpoint that named a longer one is lowered, wherever
// it stood, and a cache_control key inside a tool's input stays conversation
// content.
func TestPinPromptCacheTTLLowersEveryBreakpointTheClientChose(t *testing.T) {
	// The three states a breakpoint arrives in: the client's 1h, an explicit
	// 5m, and bare.
	body := strings.Replace(claudeCodeBody,
		`"text":"You are Claude Code.","cache_control":{"type":"ephemeral"}`,
		`"text":"You are Claude Code.","cache_control":{"type":"ephemeral","ttl":"1h"}`, 1)
	body = strings.Replace(body,
		`"text":"ok","cache_control":{"type":"ephemeral"}`,
		`"text":"ok","cache_control":{"ttl":"5m","type":"ephemeral"}`, 1)
	body = strings.Replace(body,
		`"cache_control": { "type" : "ephemeral" }`,
		`"cache_control": { "ttl" : "1h" , "type" : "ephemeral" }`, 1)
	// The tool's input carries a cache_control with a ttl of its own, which
	// is conversation content and must survive.
	body = strings.Replace(body,
		`"input":{"cache_control":{"type":"ephemeral"}}`,
		`"input":{"cache_control":{"type":"ephemeral","ttl":"1h"}}`, 1)
	require.NotEqual(t, claudeCodeBody, body)

	out, changed := PinPromptCacheTTL([]byte(body), "5m")
	require.True(t, changed)
	require.True(t, gjson.ValidBytes(out))
	for _, path := range []string{
		"system.1.cache_control",
		"messages.2.content.0.content.0.cache_control",
		"messages.2.content.1.cache_control",
	} {
		assert.Equal(t, "5m", gjson.GetBytes(out, path+".ttl").String(), path)
		assert.Equal(t, "ephemeral", gjson.GetBytes(out, path+".type").String(), path)
	}
	assert.False(t, gjson.GetBytes(out, "tools.0.cache_control.ttl").Exists(),
		"a bare breakpoint already means 5 minutes and is left as sent")
	assert.Equal(t, "1h", gjson.GetBytes(out, "messages.1.content.0.input.cache_control.ttl").String(),
		"a cache_control key inside tool input is conversation content")

	// Only the two 1h values moved, each where it stood. Every other byte,
	// the tool schema's property order included, is the client's.
	want := strings.Replace(body,
		`"text":"You are Claude Code.","cache_control":{"type":"ephemeral","ttl":"1h"}`,
		`"text":"You are Claude Code.","cache_control":{"type":"ephemeral","ttl":"5m"}`, 1)
	want = strings.Replace(want,
		`"cache_control": { "ttl" : "1h" , "type" : "ephemeral" }`,
		`"cache_control": { "ttl" : "5m" , "type" : "ephemeral" }`, 1)
	assert.Equal(t, want, string(out))
}

// The ordinary Claude Code request keeps its exact bytes: its breakpoints are
// bare, which already means 5 minutes upstream, so the prompt prefix is the
// same from turn to turn.
func TestPinPromptCacheTTLLeavesABodyThatAlreadyMeansTheTTL(t *testing.T) {
	for _, body := range []string{
		claudeCodeBody,
		strings.ReplaceAll(claudeCodeBody, `"cache_control":{"type":"ephemeral"}`, `"cache_control":{"type":"ephemeral","ttl":"5m"}`),
		`{"model":"m","messages":[{"role":"user","content":"hi"}]}`,
		`{"model":"m","cache_control":{},"messages":[{"role":"user","content":"hi"}]}`,
		`[]`,
		`not json`,
	} {
		out, changed := PinPromptCacheTTL([]byte(body), "5m")
		assert.False(t, changed, body)
		assert.Equal(t, body, string(out), body)
	}
}

func TestPinPromptCacheTTLLowersATopLevelBreakpoint(t *testing.T) {
	body := `{"model":"m","cache_control":{"type":"ephemeral","ttl":"1h"},"messages":[{"role":"user","content":"hi"}]}`
	out, changed := PinPromptCacheTTL([]byte(body), "5m")
	require.True(t, changed)
	assert.Equal(t, `{"model":"m","cache_control":{"type":"ephemeral","ttl":"5m"},"messages":[{"role":"user","content":"hi"}]}`, string(out))
}

// A 1.5 MB Claude Code turn: 300 messages with 5 KB tool results, the size of
// the largest bodies seen in production.
func BenchmarkDefaultPromptCacheTTL(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`{"model":"claude-opus-5-5","stream":true,"system":[{"type":"text","text":"x","cache_control":{"type":"ephemeral"}}],"messages":[`)
	filler := strings.Repeat("a", 5000)
	for i := range 300 {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(`{"role":"user","content":[{"type":"tool_result","tool_use_id":"t","content":[{"type":"text","text":"` + filler + `"}]}]}`)
	}
	sb.WriteString(`,{"role":"user","content":[{"type":"text","text":"go","cache_control":{"type":"ephemeral"}}]}]}`)
	body := []byte(sb.String())
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		if _, changed := DefaultPromptCacheTTL(body, "1h"); !changed {
			b.Fatal("no breakpoint filled")
		}
	}
}

// A body with no breakpoints anywhere — the shape claude-opus-5 clients send.
const opusBodyNoBreakpoints = `{"model":"claude-opus-5","max_tokens":16000,"stream":true,` +
	`"system":[{"type":"text","text":"You are a helpful assistant."}],` +
	`"tools":[{"name":"Bash","input_schema":{"type":"object","properties":{"command":{"type":"string"}}}}],` +
	`"messages":[` +
	`{"role":"user","content":[{"type":"text","text":"first turn"}]},` +
	`{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls"}}]},` +
	`{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"text","text":"ok"}]},{"type":"text","text":"continue"}]}]}`

func TestInjectPromptCacheBreakpointsAddsBreakpointsWhenClientSentNone(t *testing.T) {
	out, changed := InjectPromptCacheBreakpoints([]byte(opusBodyNoBreakpoints))
	require.True(t, changed)
	require.True(t, gjson.ValidBytes(out))

	// Last system[] item gets a breakpoint.
	assert.Equal(t, "ephemeral", gjson.GetBytes(out, "system.0.cache_control.type").String(), "system last item")
	// Last tools[] item gets a breakpoint.
	assert.Equal(t, "ephemeral", gjson.GetBytes(out, "tools.0.cache_control.type").String(), "tools last item")
	// Last content block of last user message gets a breakpoint.
	assert.Equal(t, "ephemeral", gjson.GetBytes(out, "messages.2.content.1.cache_control.type").String(), "last user content block")
	// First content block of last user message is left alone.
	assert.False(t, gjson.GetBytes(out, "messages.2.content.0.cache_control").Exists(), "first block untouched")

	// No ttl injected — that is left to DefaultPromptCacheTTL.
	assert.False(t, gjson.GetBytes(out, "system.0.cache_control.ttl").Exists(), "no ttl on system")
	assert.False(t, gjson.GetBytes(out, "tools.0.cache_control.ttl").Exists(), "no ttl on tools")
}

// The Messages API allows four breakpoints, and a body carrying one outside
// the three positions this function inserts into would exceed that if more
// were added. Any mention leaves the body as sent.
func TestInjectPromptCacheBreakpointsLeavesAnyBodyThatMentionsCacheControl(t *testing.T) {
	for name, body := range map[string]string{
		"breakpoints on every canonical position": claudeCodeBody,
		"one nested inside a tool_result block": `{"model":"m","messages":[{"role":"user","content":[` +
			`{"type":"tool_result","tool_use_id":"t","content":[{"type":"text","text":"ok","cache_control":{"type":"ephemeral"}}]}]}]}`,
		"one on the top level":          `{"model":"m","cache_control":{"type":"ephemeral"},"messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`,
		"only the words in tool output": `{"model":"m","messages":[{"role":"user","content":[{"type":"text","text":"order = {\"cache_control\":true}"}]}]}`,
	} {
		out, changed := InjectPromptCacheBreakpoints([]byte(body))
		assert.False(t, changed, name)
		assert.Equal(t, body, string(out), name)
	}
}

func TestInjectPromptCacheBreakpointsComposesWithDefaultPromptCacheTTL(t *testing.T) {
	// Injecting breakpoints followed by upgrading their ttl must produce valid JSON
	// with the 1h ttl on every injected position.
	injected, changed := InjectPromptCacheBreakpoints([]byte(opusBodyNoBreakpoints))
	require.True(t, changed)
	out, changed2 := DefaultPromptCacheTTL(injected, "1h")
	require.True(t, changed2)
	require.True(t, gjson.ValidBytes(out))

	assert.Equal(t, "1h", gjson.GetBytes(out, "system.0.cache_control.ttl").String(), "system ttl")
	assert.Equal(t, "1h", gjson.GetBytes(out, "tools.0.cache_control.ttl").String(), "tools ttl")
	assert.Equal(t, "1h", gjson.GetBytes(out, "messages.2.content.1.cache_control.ttl").String(), "last block ttl")
}

func TestInjectPromptCacheBreakpointsLeavesBodyWithNoSystem(t *testing.T) {
	// A body without system[] and tools[] — only the last user content block is targeted.
	body := `{"model":"claude-opus-5","stream":true,"messages":[{"role":"user","content":[{"type":"text","text":"hello"}]}]}`
	out, changed := InjectPromptCacheBreakpoints([]byte(body))
	require.True(t, changed)
	assert.Equal(t, "ephemeral", gjson.GetBytes(out, "messages.0.content.0.cache_control.type").String())
}

func TestInjectPromptCacheBreakpointsLeavesInvalidAndStringContent(t *testing.T) {
	for _, body := range []string{
		`[]`,
		`not json`,
		// String content on user message — no content block to target.
		`{"model":"m","messages":[{"role":"user","content":"hello"}]}`,
	} {
		out, changed := InjectPromptCacheBreakpoints([]byte(body))
		assert.False(t, changed, body)
		assert.Equal(t, body, string(out), body)
	}
}
