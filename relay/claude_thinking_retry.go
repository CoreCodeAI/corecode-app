package relay

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
	"github.com/samber/hot"
	"github.com/tidwall/gjson"
)

// strippedConversations remembers, per token and earliest thinking signature,
// a conversation whose history an upstream refused. Its client replays the
// same blocks every turn, so each later turn would fail the same way first.
// It is process memory: a restart costs each such conversation one more
// rejected attempt.
var strippedConversations = hot.NewHotCache[string, struct{}](hot.LRU, 20_000).
	WithTTL(6 * time.Hour).
	WithJanitor().
	Build()

// strippedConversationKey names a conversation by its token and its first
// thinking block, which the client replays unchanged on every later turn. It
// is "" for a request whose history carries no thinking block, which has
// nothing a signature check could refuse.
func strippedConversationKey(c *gin.Context, request *dto.ClaudeRequest) string {
	signature := firstThinkingSignature(request)
	if signature == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(signature))
	tokenID := c.GetInt(string(constant.ContextKeyTokenId))
	return strconv.Itoa(tokenID) + ":" + hex.EncodeToString(sum[:12])
}

func firstThinkingSignature(request *dto.ClaudeRequest) string {
	if request == nil {
		return ""
	}
	for _, message := range request.Messages {
		if message.Role != "assistant" {
			continue
		}
		items, ok := message.Content.([]any)
		if !ok {
			continue
		}
		for _, item := range items {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			var value any
			switch block["type"] {
			case "thinking":
				value = block["signature"]
			case "redacted_thinking":
				value = block["data"]
			default:
				continue
			}
			if s, ok := value.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

// stripThinkingBody returns the body without its history's thinking blocks,
// or false when it has none, cannot be read back, or rejectedIndex (when not
// negative) names a message of the turn in progress, which dropping history
// cannot repair. The caller closes the returned closer once the upstream call
// finishes.
func stripThinkingBody(sent common.ReplayableBody, rejectedIndex int) (common.ReplayableBody, io.Closer, bool) {
	if sent == nil {
		return nil, nil, false
	}
	reader, err := sent.NewReader()
	if err != nil {
		return nil, nil, false
	}
	raw, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		return nil, nil, false
	}
	if rejectedIndex >= 0 && rejectedIndex >= relaycommon.CurrentTurnStart(gjson.GetBytes(raw, "messages")) {
		return nil, nil, false
	}
	stripped, changed := relaycommon.StripThinkingBlocks(raw)
	if !changed {
		return nil, nil, false
	}
	body, closer, err := relaycommon.NewOutboundJSONBody(stripped)
	if err != nil {
		return nil, nil, false
	}
	return body, closer, true
}

// rejectsThinkingSignature reports whether an upstream error says a thinking
// block's signature does not verify. An upstream that pools several accounts
// or platforms behind one key serves a conversation's turns from different
// ones, and each verifies only its own blocks, so resending the same body
// fails the same way on every channel. Some resellers return it as a 500, so
// any error status is read. It reads at most 64 KB and puts it back in front
// of the rest, so a response it does not claim reaches the error handler
// unchanged.
//
// It also returns the messages index the rejection names, or -1.
func rejectsThinkingSignature(resp *http.Response) (bool, int) {
	if resp == nil || resp.StatusCode < http.StatusBadRequest || resp.Body == nil {
		return false, -1
	}
	head, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(head), resp.Body), resp.Body}
	text := strings.ToLower(string(head))
	if !strings.Contains(text, "invalid `signature` in `thinking` block") &&
		!(strings.Contains(text, "invalid") && strings.Contains(text, "signature") && strings.Contains(text, "thinking")) {
		return false, -1
	}
	if match := rejectedMessageIndex.FindStringSubmatch(text); match != nil {
		if index, err := strconv.Atoi(match[1]); err == nil {
			return true, index
		}
	}
	return true, -1
}

var rejectedMessageIndex = regexp.MustCompile(`messages\.(\d+)\.content`)
