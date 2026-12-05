package service

import (
	"encoding/json"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

const claudeCodeSessionMarker = "_session_"

// claudeCodeUserIDSource reports a key source that reads Anthropic metadata.user_id.
func claudeCodeUserIDSource(source operation_setting.ChannelAffinityKeySource) bool {
	return strings.TrimSpace(source.Type) == "gjson" && strings.TrimSpace(source.Path) == "metadata.user_id"
}

// claudeCodeUserIDString returns metadata.user_id only when that field is a JSON
// string. Claude Code's session id lives inside the string. An object is not that
// form: parsing its raw text would treat a nested session_id as the conversation
// and pin every request that reuses it.
func claudeCodeUserIDString(c *gin.Context) (string, bool) {
	if c == nil {
		return "", false
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return "", false
	}
	values, err := common.ReadBodyJSONFields(storage, "metadata.user_id")
	if err != nil || len(values) == 0 || !values[0].Exists() || values[0].Type != ojson.String {
		return "", false
	}
	return strings.TrimSpace(values[0].String()), true
}

// claudeCodeSessionID returns the Claude Code session UUID carried in a string
// metadata.user_id. Claude Code writes either a legacy "user_…_account_…_session_<uuid>"
// or, since 2.1.78, a JSON string {"device_id","account_uuid","session_id"}. The caller
// must pass that string, not the raw text of a JSON object. Any other value is an
// end-user id, not a session, and returns empty. The UUID is lowercase.
func claudeCodeSessionID(userID string) string {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return ""
	}
	if strings.HasPrefix(userID, "{") {
		var parsed struct {
			SessionID string `json:"session_id"`
		}
		if json.Unmarshal([]byte(userID), &parsed) != nil {
			return ""
		}
		return canonicalSessionUUID(parsed.SessionID)
	}
	index := strings.LastIndex(userID, claudeCodeSessionMarker)
	if !strings.HasPrefix(userID, "user_") || index < 0 {
		return ""
	}
	return canonicalSessionUUID(userID[index+len(claudeCodeSessionMarker):])
}

// canonicalSessionUUID accepts an 8-4-4-4-12 hexadecimal UUID and returns it in lowercase.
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
