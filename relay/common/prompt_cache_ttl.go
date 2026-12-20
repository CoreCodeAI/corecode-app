package common

import (
	"bytes"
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
	forEachCacheControlHolder(root, visit)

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

// PinPromptCacheTTL lowers every cache_control breakpoint of a Claude
// Messages body that asks for a longer cache than the given ttl, so the body
// asks for no more than the upstream keeps.
//
// It is for an upstream that honours only the 5-minute cache while billing a
// 1-hour breakpoint at the 1-hour write price. Asking such an upstream for an
// hour buys nothing and costs 1.6x the write, so the relay asks for the
// duration the upstream actually keeps, and the customer's bill follows the
// usage the upstream then reports for what was sent.
//
// Unlike DefaultPromptCacheTTL this overrides the client: a client asking for
// an hour from an upstream that gives five minutes would pay the hour's price
// for a five-minute entry. The two never run on the same request.
//
// Only a breakpoint that names another ttl is rewritten, and only its value.
// A bare breakpoint is left exactly as sent: bare already means 5 minutes, and
// Claude Code sends nothing else, so the ordinary request keeps its bytes and
// its prompt prefix from turn to turn. It visits the places
// DefaultPromptCacheTTL does. An offset gjson cannot place, or a result that
// is not valid JSON, leaves the body as sent.
func PinPromptCacheTTL(body []byte, ttl string) ([]byte, bool) {
	// Each edit replaces the ttl value at body[start:end].
	type edit struct {
		start, end int
	}
	var edits []edit
	failed := false
	visit := func(holder gjson.Result) {
		existing := holder.Get("cache_control.ttl")
		if !existing.Exists() {
			return
		}
		if existing.Type == gjson.String && existing.String() == ttl {
			return
		}
		end := existing.Index + len(existing.Raw)
		if existing.Index <= 0 || end > len(body) || string(body[existing.Index:end]) != existing.Raw {
			// An offset gjson could not place; leave the body as sent.
			failed = true
			return
		}
		edits = append(edits, edit{start: existing.Index, end: end})
	}

	root := gjson.ParseBytes(body)
	if !root.IsObject() {
		return body, false
	}
	forEachCacheControlHolder(root, visit)

	if failed || len(edits) == 0 {
		return body, false
	}
	slices.SortFunc(edits, func(a, b edit) int { return a.start - b.start })
	quoted := strconv.Quote(ttl)
	out := make([]byte, 0, len(body)+len(edits)*len(quoted))
	last := 0
	for _, change := range edits {
		if change.start < last {
			// Overlapping edits would corrupt the body; send it as it came.
			return body, false
		}
		out = append(out, body[last:change.start]...)
		out = append(out, quoted...)
		last = change.end
	}
	out = append(out, body[last:]...)
	if !gjson.ValidBytes(out) {
		// Each edit only replaces a ttl value gjson placed, so this should
		// not happen; a body the upstream would reject must never leave.
		return body, false
	}
	return out, true
}

// forEachCacheControlHolder calls visit for every object of a Claude Messages
// body the API reads a cache_control breakpoint from: the top level, the
// system and tool definitions, the message content blocks, and the blocks
// inside a tool_result. A cache_control key anywhere else, such as inside a
// tool's input, is conversation content and is never visited.
func forEachCacheControlHolder(root gjson.Result, visit func(gjson.Result)) {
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
}

// InjectPromptCacheBreakpoints adds cache_control breakpoints to a Claude
// Messages body, for models that cache only where the body asks them to
// (claude-opus-5) and clients that send no breakpoints at all. Breakpoints go
// on the last system[] item, the last tools[] item and the last content block
// of the last user message: the three positions that carry the longest shared
// prefix from turn to turn.
//
// A body that mentions cache_control anywhere returns unchanged. The Messages
// API allows at most four breakpoints, and one arriving somewhere this
// function does not insert into — a nested tool_result block, the top level —
// already shows the client manages its own layout. Refusing on any mention
// keeps the added count from ever passing a limit this function cannot see;
// tool output that happens to contain the words costs only the injection that
// body would have had.
//
// The inserted breakpoints have no ttl, so a following DefaultPromptCacheTTL
// gives them the relay's default.
func InjectPromptCacheBreakpoints(body []byte) ([]byte, bool) {
	if bytes.Contains(body, []byte("cache_control")) {
		return body, false
	}
	root := gjson.ParseBytes(body)
	if !root.IsObject() {
		return body, false
	}
	// objectEnd returns the offset of an object's closing brace, and whether
	// gjson placed it there in this body.
	objectEnd := func(obj gjson.Result) (int, bool) {
		end := obj.Index + len(obj.Raw) - 1
		if obj.Index <= 0 || end >= len(body) || string(body[obj.Index:end+1]) != obj.Raw {
			return 0, false
		}
		return end, true
	}
	lastItem := func(list gjson.Result) (int, bool) {
		var last gjson.Result
		list.ForEach(func(_, item gjson.Result) bool {
			last = item
			return true
		})
		if !last.Exists() {
			return 0, false
		}
		return objectEnd(last)
	}

	var ends []int
	if end, ok := lastItem(root.Get("system")); ok {
		ends = append(ends, end)
	}
	if end, ok := lastItem(root.Get("tools")); ok {
		ends = append(ends, end)
	}
	var lastUser gjson.Result
	root.Get("messages").ForEach(func(_, message gjson.Result) bool {
		if message.Get("role").String() == "user" {
			lastUser = message
		}
		return true
	})
	if end, ok := lastItem(lastUser.Get("content")); ok {
		ends = append(ends, end)
	}
	if len(ends) == 0 {
		return body, false
	}

	slices.Sort(ends)
	const marker = `,"cache_control":{"type":"ephemeral"}`
	out := make([]byte, 0, len(body)+len(ends)*len(marker))
	pos := 0
	for _, end := range ends {
		out = append(out, body[pos:end]...)
		out = append(out, marker...)
		pos = end
	}
	out = append(out, body[pos:]...)
	if !gjson.ValidBytes(out) {
		// Insertion only adds a field to objects gjson placed, so this should
		// not happen; a body the upstream would reject must never leave.
		return body, false
	}
	return out, true
}
