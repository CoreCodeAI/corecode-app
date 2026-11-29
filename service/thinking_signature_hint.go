package service

import (
	"strings"

	"github.com/QuantumNous/new-api/i18n"
	"github.com/gin-gonic/gin"
)

// withThinkingSignatureHint appends a hint to an upstream error message that
// reports an invalid thinking signature, once. Anthropic's 400 means a client
// resumed a Claude Code session another provider served: the thinking is
// signed elsewhere, every account rejects it the same way, and retrying cannot
// help, so the customer has to leave that history behind.
//
// The hint is translated like every other message the backend returns to an AI
// client. A reader who stated no language gets the Chinese text with the
// English gloss (i18n.TBilingual), so a non-Chinese reader can act on it.
func withThinkingSignatureHint(c *gin.Context, message string) string {
	if !strings.Contains(message, "Invalid `signature` in `") || !strings.Contains(message, "thinking` block") {
		return message
	}
	if strings.Contains(message, "CoreCode 提示：") || strings.Contains(message, "CoreCode notice:") {
		return message
	}
	return message + " " + i18n.TBilingual(c, i18n.MsgRelayThinkingSignatureHint)
}
