package common

import (
	"bytes"
	"slices"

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

// CurrentTurnStart returns the index of the last user message that carries
// more than tool results, the real prompt; the assistant messages after it are
// the tool-use turn in progress. It is -1 when no such message exists.
func CurrentTurnStart(messages gjson.Result) int {
	items := messages.Array()
	for index := len(items) - 1; index >= 0; index-- {
		message := items[index]
		if message.Get("role").String() != "user" {
			continue
		}
		content := message.Get("content")
		if !content.IsArray() {
			return index
		}
		realInput := false
		content.ForEach(func(_, block gjson.Result) bool {
			realInput = block.Get("type").String() != "tool_result"
			return !realInput
		})
		if realInput {
			return index
		}
	}
	return -1
}

// TurnInProgressHasThinking reports whether the tool-use turn in progress
// replays a thinking block, which only an upstream that accepts its signature
// can continue.
func TurnInProgressHasThinking(messages gjson.Result) bool {
	items := messages.Array()
	for _, message := range items[CurrentTurnStart(messages)+1:] {
		if message.Get("role").String() == "assistant" && slices.ContainsFunc(message.Get("content").Array(), isThinkingBlock) {
			return true
		}
	}
	return false
}

// StripThinkingBlocks removes the thinking and redacted_thinking blocks of the
// assistant turns before the last real user prompt, and reports whether it
// removed any. The turn in progress keeps its blocks: the API requires them
// while a tool-use loop continues. Each turn's text and tool_use blocks stay;
// an assistant turn left with no content is dropped. It follows the engine's
// claudethinking.StripStale. The body is spliced rather than re-marshaled, so
// system, tools and every other byte stay as sent and keep their cached
// prefix.
func StripThinkingBlocks(body []byte) ([]byte, bool) {
	messages := gjson.GetBytes(body, "messages")
	if !messages.IsArray() || messages.Index <= 0 {
		return body, false
	}
	boundary := CurrentTurnStart(messages)
	var rebuilt bytes.Buffer
	rebuilt.Grow(len(messages.Raw))
	rebuilt.WriteByte('[')
	written := 0
	changed := false
	index := -1
	messages.ForEach(func(_, message gjson.Result) bool {
		index++
		if index > boundary || message.Get("role").String() != "assistant" {
			if written > 0 {
				rebuilt.WriteByte(',')
			}
			rebuilt.WriteString(message.Raw)
			written++
			return true
		}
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
