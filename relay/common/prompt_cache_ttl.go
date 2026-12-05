package common

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

// ExtendedCacheTTLBeta is the anthropic-beta value Claude Code sends with
// 1-hour cache breakpoints.
const ExtendedCacheTTLBeta = "extended-cache-ttl-2025-04-11"

// ClientCacheTTLHeader is the request header a client sends to keep the
// upstream's 5-minute default instead of the relay's. Claude Code cannot say
// so in the body: with CLAUDE_CODE_PROMPT_CACHE_TTL=5m it still sends bare
// breakpoints, the same bytes as no setting. Its ANTHROPIC_CUSTOM_HEADERS
// can send this header. The header is the relay's own and never goes
// upstream.
const ClientCacheTTLHeader = "X-CoreCode-Cache-TTL"

// ClientKeepsFiveMinuteCacheTTL reports whether the request asked, through
// ClientCacheTTLHeader, for its bare breakpoints to stay at 5 minutes. Only
// "5m" counts; any other value leaves the relay's default in force.
func ClientKeepsFiveMinuteCacheTTL(header http.Header) bool {
	return strings.TrimSpace(header.Get(ClientCacheTTLHeader)) == "5m"
}

// DefaultPromptCacheTTL gives every cache_control breakpoint of a Claude
// Messages body the given ttl, when the client set a ttl on none of them.
//
// A breakpoint without ttl means 5 minutes upstream, and Claude Code sends
// none unless CLAUDE_CODE_PROMPT_CACHE_TTL is set, so the client's default
// takes the relay's. A ttl on any breakpoint is the client's own choice and
// leaves the whole body as sent: Anthropic rejects a 1h breakpoint after a 5m
// one, so mixing the client's values with the default could fail the request.
//
// Only the places the Messages API reads breakpoints from are visited: the
// top level, system and tool definitions, message content blocks, and the
// blocks inside a tool_result. A cache_control key elsewhere, such as inside a
// tool's input, is conversation content. The rest of the body keeps its bytes,
// so the prompt prefix stays identical from turn to turn.
func DefaultPromptCacheTTL(body []byte, ttl string) ([]byte, bool) {
	type breakpoint struct {
		end   int // offset of the object's closing brace
		empty bool
	}
	var breakpoints []breakpoint
	clientChose := false
	visit := func(holder gjson.Result) {
		cacheControl := holder.Get("cache_control")
		if !cacheControl.Exists() {
			return
		}
		if !cacheControl.IsObject() || cacheControl.Get("ttl").Exists() {
			clientChose = true
			return
		}
		end := cacheControl.Index + len(cacheControl.Raw) - 1
		if cacheControl.Index <= 0 || end >= len(body) || string(body[cacheControl.Index:end+1]) != cacheControl.Raw {
			// An offset gjson could not place; leave the body as sent.
			clientChose = true
			return
		}
		inner := strings.TrimSpace(cacheControl.Raw[1 : len(cacheControl.Raw)-1])
		breakpoints = append(breakpoints, breakpoint{end: end, empty: inner == ""})
	}

	root := gjson.ParseBytes(body)
	if !root.IsObject() {
		return body, false
	}
	visit(root)
	for _, field := range []string{"system", "tools"} {
		if list := root.Get(field); list.IsArray() {
			list.ForEach(func(_, item gjson.Result) bool {
				visit(item)
				return true
			})
		}
	}
	root.Get("messages").ForEach(func(_, message gjson.Result) bool {
		content := message.Get("content")
		if !content.IsArray() {
			return true
		}
		content.ForEach(func(_, block gjson.Result) bool {
			visit(block)
			if block.Get("type").String() == "tool_result" {
				if nested := block.Get("content"); nested.IsArray() {
					nested.ForEach(func(_, inner gjson.Result) bool {
						visit(inner)
						return true
					})
				}
			}
			return true
		})
		return true
	})

	if clientChose || len(breakpoints) == 0 {
		return body, false
	}
	slices.SortFunc(breakpoints, func(a, b breakpoint) int { return a.end - b.end })
	field := `"ttl":` + strconv.Quote(ttl)
	out := make([]byte, 0, len(body)+len(breakpoints)*(len(field)+1))
	last := 0
	for _, point := range breakpoints {
		out = append(out, body[last:point.end]...)
		if !point.empty {
			out = append(out, ',')
		}
		out = append(out, field...)
		last = point.end
	}
	out = append(out, body[last:]...)
	if !gjson.ValidBytes(out) {
		// Insertion only adds a field to objects gjson placed, so this should
		// not happen; a body the upstream would reject must never leave.
		return body, false
	}
	return out, true
}

// InjectPromptCacheBreakpoints adds cache_control breakpoints to a Claude
// Messages body that carries none at the canonical positions, so models that
// require explicit breakpoints (such as claude-opus-5) can benefit from
// prompt caching. Breakpoints are placed at the last item in system[], the
// last item in tools[], and the last content block of the last user message —
// the positions that maximize cache reuse across turns.
//
// If any canonical position already has a cache_control key the body is
// returned unchanged: the client's choices are respected. The function only
// acts when none of those positions carry a breakpoint.
//
// The injected breakpoints carry no ttl, so a following call to
// DefaultPromptCacheTTL can upgrade them to the relay's default.
func InjectPromptCacheBreakpoints(body []byte) ([]byte, bool) {
	type insertion struct {
		end int // offset just before the object's closing brace
	}

	root := gjson.ParseBytes(body)
	if !root.IsObject() {
		return body, false
	}

	// objectEnd returns the closing-brace offset and whether gjson placed it.
	objectEnd := func(obj gjson.Result) (int, bool) {
		end := obj.Index + len(obj.Raw) - 1
		if obj.Index <= 0 || end >= len(body) || string(body[obj.Index:end+1]) != obj.Raw {
			return 0, false
		}
		return end, true
	}

	var insertions []insertion

	// Last system[] item.
	if system := root.Get("system"); system.IsArray() {
		var last gjson.Result
		system.ForEach(func(_, item gjson.Result) bool {
			last = item
			return true
		})
		if last.Exists() {
			if last.Get("cache_control").Exists() {
				return body, false
			}
			if end, ok := objectEnd(last); ok {
				insertions = append(insertions, insertion{end: end})
			}
		}
	}

	// Last tools[] item.
	if tools := root.Get("tools"); tools.IsArray() {
		var last gjson.Result
		tools.ForEach(func(_, item gjson.Result) bool {
			last = item
			return true
		})
		if last.Exists() {
			if last.Get("cache_control").Exists() {
				return body, false
			}
			if end, ok := objectEnd(last); ok {
				insertions = append(insertions, insertion{end: end})
			}
		}
	}

	// Last content block of the last user message.
	if messages := root.Get("messages"); messages.IsArray() {
		var lastUser gjson.Result
		messages.ForEach(func(_, msg gjson.Result) bool {
			if msg.Get("role").String() == "user" {
				lastUser = msg
			}
			return true
		})
		if lastUser.Exists() {
			if content := lastUser.Get("content"); content.IsArray() {
				var lastBlock gjson.Result
				content.ForEach(func(_, block gjson.Result) bool {
					lastBlock = block
					return true
				})
				if lastBlock.Exists() {
					if lastBlock.Get("cache_control").Exists() {
						return body, false
					}
					if end, ok := objectEnd(lastBlock); ok {
						insertions = append(insertions, insertion{end: end})
					}
				}
			}
		}
	}

	if len(insertions) == 0 {
		return body, false
	}

	slices.SortFunc(insertions, func(a, b insertion) int { return a.end - b.end })
	const marker = `,"cache_control":{"type":"ephemeral"}`
	out := make([]byte, 0, len(body)+len(insertions)*len(marker))
	pos := 0
	for _, ins := range insertions {
		out = append(out, body[pos:ins.end]...)
		out = append(out, marker...)
		pos = ins.end
	}
	out = append(out, body[pos:]...)
	if !gjson.ValidBytes(out) {
		return body, false
	}
	return out, true
}
