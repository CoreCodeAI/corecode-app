package sessioncapture

import (
	"strings"

	"github.com/tidwall/gjson"
)

const claudeCodeLegacySessionMarker = "_session_"

// claudeCodeSessionID returns the Claude Code session UUID carried in an
// Anthropic request's metadata.user_id. Claude Code has used two forms: the
// legacy "user_<hex>_account_<uuid>_session_<uuid>" string and, since 2.1.78,
// a JSON string with a session_id field. A plain user_id is a stable end-user
// identifier, not a session, and is ignored.
func claudeCodeSessionID(body []byte) string {
	field := gjson.GetBytes(body, "metadata.user_id")
	if field.Type != gjson.String {
		return ""
	}
	userID := field.Str
	if strings.HasPrefix(userID, "{") {
		sessionID := gjson.Get(userID, "session_id")
		if !gjson.Valid(userID) || sessionID.Type != gjson.String {
			return ""
		}
		return canonicalSessionUUID(sessionID.Str)
	}
	index := strings.LastIndex(userID, claudeCodeLegacySessionMarker)
	if !strings.HasPrefix(userID, "user_") || index < 0 {
		return ""
	}
	return canonicalSessionUUID(userID[index+len(claudeCodeLegacySessionMarker):])
}

// canonicalSessionUUID accepts only an 8-4-4-4-12 hexadecimal UUID and
// normalizes it to lower case.
func canonicalSessionUUID(value string) string {
	if len(value) != 36 {
		return ""
	}
	for index := range len(value) {
		character := value[index]
		switch index {
		case 8, 13, 18, 23:
			if character != '-' {
				return ""
			}
			continue
		}
		if !(character >= '0' && character <= '9' || character >= 'a' && character <= 'f' || character >= 'A' && character <= 'F') {
			return ""
		}
	}
	return strings.ToLower(value)
}
