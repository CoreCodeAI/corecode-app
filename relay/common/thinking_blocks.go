package common

import (
	"bytes"

	"github.com/tidwall/gjson"
)

// isThinkingBlock reports whether a content block is reasoning the upstream
// signed: a thinking or a redacted_thinking block.
func isThinkingBlock(block gjson.Result) bool {
	switch block.Get("type").String() {
	case "thinking", "redacted_thinking":
		return true
	}
	return false
}

// StripThinkingBlocks removes every thinking and redacted_thinking block from
// a Messages body's history and reports whether it removed any. Each turn's
// text and tool_use blocks stay; an assistant turn left with no content is
// dropped. Removing all of them is the recovery the API documents for a
// history whose signatures it cannot verify. The body is spliced rather than
// re-marshaled, so system, tools and every other byte stay as sent and keep
// their cached prefix.
func StripThinkingBlocks(body []byte) ([]byte, bool) {
	messages := gjson.GetBytes(body, "messages")
	if !messages.IsArray() || messages.Index <= 0 {
		return body, false
	}
	var rebuilt bytes.Buffer
	rebuilt.Grow(len(messages.Raw))
	rebuilt.WriteByte('[')
	written := 0
	changed := false
	messages.ForEach(func(_, message gjson.Result) bool {
		raw, keep, edited := stripMessageThinking(message)
		changed = changed || edited
		if keep {
			if written > 0 {
				rebuilt.WriteByte(',')
			}
			rebuilt.WriteString(raw)
			written++
		}
		return true
	})
	if !changed {
		return body, false
	}
	rebuilt.WriteByte(']')
	start := messages.Index
	end := start + len(messages.Raw)
	out := make([]byte, 0, len(body)-len(messages.Raw)+rebuilt.Len())
	out = append(out, body[:start]...)
	out = append(out, rebuilt.Bytes()...)
	out = append(out, body[end:]...)
	return out, true
}

// stripMessageThinking returns a message's raw JSON without its thinking
// blocks, whether the message still has content, and whether it changed.
func stripMessageThinking(message gjson.Result) (string, bool, bool) {
	content := message.Get("content")
	if !content.IsArray() || content.Index <= message.Index {
		return message.Raw, true, false
	}
	var kept bytes.Buffer
	kept.WriteByte('[')
	count := 0
	removed := false
	content.ForEach(func(_, block gjson.Result) bool {
		if isThinkingBlock(block) {
			removed = true
			return true
		}
		if count > 0 {
			kept.WriteByte(',')
		}
		kept.WriteString(block.Raw)
		count++
		return true
	})
	if !removed {
		return message.Raw, true, false
	}
	if count == 0 {
		return "", false, true
	}
	kept.WriteByte(']')
	start := content.Index - message.Index
	end := start + len(content.Raw)
	return message.Raw[:start] + kept.String() + message.Raw[end:], true, true
}
