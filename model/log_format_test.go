package model

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFormatUserLogsStripsQuotaSaturation verifies the admin-only quota
// saturation marker (nested under other.admin_info) is removed for non-admin
// log views, since formatUserLogs strips the whole admin_info object.
func TestFormatUserLogsStripsQuotaSaturation(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"model_price": 0.004,
		"admin_info": map[string]any{
			"quota_saturation": map[string]any{
				"op":      "QuotaFromDecimal",
				"kind":    "overflow",
				"clamped": common.MaxQuota,
			},
		},
	})
	logs := []*Log{{Other: other}}

	formatUserLogs(logs, 0)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	_, hasAdminInfo := parsed["admin_info"]
	require.False(t, hasAdminInfo, "admin_info (and nested quota_saturation) must be stripped for non-admin views")
	// Non-admin billing fields remain visible.
	require.Contains(t, parsed, "model_price")
}

func TestTaskPluginLogVisibilityIsRoleSeparated(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"model_price": 1.25,
		"admin_info": map[string]any{
			"task_plugin": map[string]any{
				"key":     "document-parser",
				"name":    "Document Parser",
				"version": "1.2.3",
			},
		},
		"root_info": map[string]any{
			"upstream_task_id": "upstream-private",
			"task_plugin": map[string]any{
				"generation": 42,
			},
		},
	})

	t.Run("user", func(t *testing.T) {
		logs := []*Log{{Other: other}}
		formatUserLogs(logs, 0)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.NotContains(t, parsed, "admin_info")
		assert.NotContains(t, parsed, "root_info")
		assert.Equal(t, 1.25, parsed["model_price"])
	})

	t.Run("admin", func(t *testing.T) {
		logs := []*Log{{Other: other}}
		FormatAdminLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Contains(t, parsed, "admin_info")
		assert.NotContains(t, parsed, "root_info")
	})

	t.Run("root", func(t *testing.T) {
		logs := []*Log{{Other: other}}
		FormatRootLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Contains(t, parsed, "admin_info")
		assert.Contains(t, parsed, "root_info")
	})
}

func TestLegacyLogOtherVisibilityIsRoleSeparated(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"request_path":  "/v1/chat/completions",
		"channel_id":    202,
		"channel_name":  "legacy-secret-channel",
		"channel_type":  1,
		"reject_reason": "legacy-policy-rejection",
		"admin_info": map[string]any{
			"existing_admin_field": "preserved",
		},
		"root_info": map[string]any{
			"upstream_request_id": "upstream-private",
		},
		"audit_info": map[string]any{
			"method": "POST",
		},
	})

	t.Run("user", func(t *testing.T) {
		logs := []*Log{{
			Id:          99,
			ChannelId:   77,
			ChannelName: "resolved-secret-channel",
			Other:       other,
		}}

		formatUserLogs(logs, 10)

		assert.Equal(t, 11, logs[0].Id)
		assert.Equal(t, 77, logs[0].ChannelId)
		assert.Empty(t, logs[0].ChannelName)
		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Equal(t, "/v1/chat/completions", parsed["request_path"])
		for _, key := range []string{
			"channel_id",
			"channel_name",
			"channel_type",
			"reject_reason",
			"admin_info",
			"root_info",
			"audit_info",
		} {
			assert.NotContains(t, parsed, key)
		}
	})

	t.Run("admin", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatAdminLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Equal(t, "legacy-secret-channel", parsed["channel_name"])
		assert.NotContains(t, parsed, "reject_reason")
		assert.NotContains(t, parsed, "root_info")
		assert.Contains(t, parsed, "audit_info")
		adminInfo, ok := parsed["admin_info"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "preserved", adminInfo["existing_admin_field"])
		assert.Equal(t, "legacy-policy-rejection", adminInfo["reject_reason"])
	})

	t.Run("root", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatRootLogs(logs)

		parsed, err := common.StrToMap(logs[0].Other)
		require.NoError(t, err)
		assert.Equal(t, "legacy-secret-channel", parsed["channel_name"])
		assert.NotContains(t, parsed, "reject_reason")
		assert.Contains(t, parsed, "root_info")
		assert.Contains(t, parsed, "audit_info")
		adminInfo, ok := parsed["admin_info"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "preserved", adminInfo["existing_admin_field"])
		assert.Equal(t, "legacy-policy-rejection", adminInfo["reject_reason"])
	})
}

func TestLegacyRejectReasonDoesNotOverrideScopedValue(t *testing.T) {
	other := common.MapToJsonStr(map[string]any{
		"reject_reason": "legacy-value",
		"admin_info": map[string]any{
			"reject_reason": "scoped-value",
		},
	})
	logs := []*Log{{Other: other}}

	FormatRootLogs(logs)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, parsed, "reject_reason")
	adminInfo, ok := parsed["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "scoped-value", adminInfo["reject_reason"])
}

func TestLegacyRejectReasonHandlesNullAdminInfo(t *testing.T) {
	logs := []*Log{{Other: `{"reject_reason":"legacy-value","admin_info":null}`}}

	FormatAdminLogs(logs)

	parsed, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, parsed, "reject_reason")
	adminInfo, ok := parsed["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "legacy-value", adminInfo["reject_reason"])
}

func TestLogFormattingPreservesLargeIntegerLexemes(t *testing.T) {
	const other = `{"public_id":9007199254740993,"admin_info":{"admin_id":9007199254740995},"root_info":{"generation":18446744073709551615}}`

	t.Run("user", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		formatUserLogs(logs, 0)

		assert.Contains(t, logs[0].Other, `"public_id":9007199254740993`)
		assert.NotContains(t, logs[0].Other, "admin_id")
		assert.NotContains(t, logs[0].Other, "generation")
	})

	t.Run("admin", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatAdminLogs(logs)

		assert.Contains(t, logs[0].Other, `"public_id":9007199254740993`)
		assert.Contains(t, logs[0].Other, `"admin_id":9007199254740995`)
		assert.NotContains(t, logs[0].Other, "generation")
	})

	t.Run("root", func(t *testing.T) {
		logs := []*Log{{Other: other}}

		FormatRootLogs(logs)

		assert.Equal(t, other, logs[0].Other)
	})

	t.Run("unprivileged", func(t *testing.T) {
		const unprivileged = `{"public_id":9007199254740993,"model_price":0.004}`

		userLogs := []*Log{{Other: unprivileged}}
		formatUserLogs(userLogs, 0)
		assert.Equal(t, unprivileged, userLogs[0].Other)

		adminLogs := []*Log{{Other: unprivileged}}
		FormatAdminLogs(adminLogs)
		assert.Equal(t, unprivileged, adminLogs[0].Other)
	})
}

// TestRecordClientIPIsHiddenFromUsersWhoDidNotAskForIt checks that
// log_setting.record_client_ip records every client IP for administrators,
// while a user sees IPs in their own logs only after turning on their own IP
// setting.
func TestRecordClientIPIsHiddenFromUsersWhoDidNotAskForIt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logSetting := operation_setting.GetLogSetting()
	previous := logSetting.RecordClientIP
	t.Cleanup(func() { logSetting.RecordClientIP = previous })

	optedIn := &User{Username: "ip-opted-in", AffCode: "ipin", Status: common.UserStatusEnabled, Setting: `{"record_ip_log":true}`}
	optedOut := &User{Username: "ip-opted-out", AffCode: "ipout", Status: common.UserStatusEnabled}
	require.NoError(t, DB.Create(optedIn).Error)
	require.NoError(t, DB.Create(optedOut).Error)

	record := func(userId int, token int) {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
		c.Request.RemoteAddr = "203.0.113.7:4321"
		RecordConsumeLog(c, userId, RecordConsumeLogParams{TokenId: token, ModelName: "claude-opus-5-5"})
	}
	storedIp := func(token int) string {
		var log Log
		require.NoError(t, LOG_DB.Where("token_id = ?", token).Order("id desc").First(&log).Error)
		return log.Ip
	}

	logSetting.RecordClientIP = false
	record(optedOut.Id, 990001)
	assert.Empty(t, storedIp(990001), "without the operator switch an opted-out user's IP is not recorded")

	logSetting.RecordClientIP = true
	record(optedOut.Id, 990002)
	record(optedIn.Id, 990003)
	assert.Equal(t, "203.0.113.7", storedIp(990002))
	assert.Equal(t, "203.0.113.7", storedIp(990003))

	logs := []*Log{
		{UserId: optedOut.Id, Ip: "203.0.113.7"},
		{UserId: optedIn.Id, Ip: "203.0.113.7"},
	}
	formatUserLogs(logs, 0)
	assert.Empty(t, logs[0].Ip, "a user who did not turn on IP logging does not see it")
	assert.Equal(t, "203.0.113.7", logs[1].Ip)

	var streamed []string
	require.NoError(t, StreamUserLogs(context.Background(), optedOut.Id, LogFilter{}, func(log *Log) error {
		streamed = append(streamed, log.Ip)
		return nil
	}))
	require.NotEmpty(t, streamed)
	for _, ip := range streamed {
		assert.Empty(t, ip, "an export of an opted-out user's logs carries no IP")
	}
}

// TestRequestBodyReadIsAdminOnly pins that how a request body was read reaches
// administrators and not the customer who sent it.
func TestRequestBodyReadIsAdminOnly(t *testing.T) {
	other := NewLogOther()
	other.SetPublic("model_price", 0.004)
	other.SetAdmin("request_body", common.RequestBodyRead{ContentLength: 4096, Bytes: 20, ReadMs: 79000, Error: "unexpected EOF"})
	userLogs := []*Log{{Other: other.JSONString()}}
	adminLogs := []*Log{{Other: other.JSONString()}}

	formatUserLogs(userLogs, 0)
	FormatAdminLogs(adminLogs)

	userView, err := common.StrToMap(userLogs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, userView, "admin_info")
	assert.Contains(t, userView, "model_price")

	adminView, err := common.StrToMap(adminLogs[0].Other)
	require.NoError(t, err)
	adminInfo, ok := adminView["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, map[string]any{
		"content_length": float64(4096), "bytes": float64(20), "read_ms": float64(79000), "error": "unexpected EOF",
	}, adminInfo["request_body"])
}

// A customer's own error log does not carry the group an upstream named: a
// supplier's group name tells the customer what the supplier sells. The stored
// row keeps it, so administrators and the site's own counts still read it.
func TestUserLogViewHidesTheUpstreamGroupName(t *testing.T) {
	const stored = "status_code=503, No available channel for model claude-opus-5-5 under group Claude 真0注入开透传-可蒸馏-特殊 (distributor)"

	userView := []*Log{{Type: LogTypeError, Content: stored}}
	formatUserLogs(userView, 0)
	assert.Equal(t, "CoreCode could not complete this request.", userView[0].Content)

	adminView := []*Log{{Type: LogTypeError, Content: stored}}
	FormatAdminLogs(adminView)
	assert.Equal(t, stored, adminView[0].Content, "an administrator still reads the upstream's own wording")
}

func TestUserErrorLogsHideProviderDiagnostics(t *testing.T) {
	log := Log{Type: LogTypeError, ChannelId: 4, RequestId: "cc-id", UpstreamRequestId: "private-id",
		Content: "status_code=503, routing failed under group private-group", Other: `{"request_path":"/v1/messages","status_code":503,"error_type":"private-type","error_code":"private-code","stream_status":{"end_error":"private-end","errors":["private-event"]}}`}
	admin := log
	FormatAdminLogs([]*Log{&admin})
	assert.Contains(t, admin.Content, "private-group")
	assert.Contains(t, admin.Other, "private-code")
	formatUserLogs([]*Log{&log}, 0)
	body, err := common.Marshal(log)
	require.NoError(t, err)
	assert.NotContains(t, string(body), "private-")
	assert.Contains(t, log.Content, "CoreCode")
	assert.Equal(t, "cc-id", log.RequestId)
	assert.Contains(t, log.Other, `"status_code":503`)
}
