package controller

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestProcessChannelErrorUsesSnapshotWithoutLeakingChannelMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousRedisEnabled := common.RedisEnabled
	previousMainDatabaseType := common.MainDatabaseType()
	previousLogDatabaseType := common.LogDatabaseType()
	previousErrorLogEnabled := constant.ErrorLogEnabled

	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, database.AutoMigrate(&model.User{}, &model.Log{}))
	model.DB, model.LOG_DB = database, database
	common.RedisEnabled = false
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	constant.ErrorLogEnabled = true
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.RedisEnabled = previousRedisEnabled
		common.SetDatabaseTypes(previousMainDatabaseType, previousLogDatabaseType)
		constant.ErrorLogEnabled = previousErrorLogEnabled
		require.NoError(t, sqlDB.Close())
	})

	require.NoError(t, database.Create(&model.User{Id: 7, Username: "log-owner", Group: "default"}).Error)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Set("id", 7)
	ctx.Set("username", "log-owner")
	ctx.Set("token_name", "test-token")
	ctx.Set("token_id", 11)
	ctx.Set("original_model", "gpt-test")
	ctx.Set("group", "default")
	ctx.Set("channel_id", 202)
	ctx.Set("channel_name", "mutable-context-channel")
	ctx.Set("channel_type", 9)
	ctx.Set("use_channel", []string{"101"})
	ctx.Set(common.UpstreamRequestIdKey, "oneapi-upstream-1")
	ctx.Set(common.UpstreamGPTLoadRequestIdKey, "gptload-upstream-1")
	common.SetContextKey(ctx, constant.ContextKeyRequestStartTime, time.Now().Add(-time.Second))

	channelSnapshot := types.ChannelError{
		ChannelId:   101,
		ChannelType: 1,
		ChannelName: "snapshot-channel",
		AutoBan:     false,
	}
	apiErr := types.NewOpenAIError(errors.New("upstream failed"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway)

	processChannelError(ctx, channelSnapshot, apiErr, nil, false)

	var stored model.Log
	require.NoError(t, database.First(&stored).Error)
	assert.Equal(t, "gptload-upstream-1", stored.UpstreamRequestId, "gpt-load's request ID takes precedence over X-Oneapi-Request-Id")
	assert.Equal(t, channelSnapshot.ChannelId, stored.ChannelId)
	storedOther, err := common.StrToMap(stored.Other)
	require.NoError(t, err)
	assert.Equal(t, float64(http.StatusBadGateway), storedOther["status_code"])
	for _, key := range []string{"channel_id", "channel_name", "channel_type"} {
		assert.NotContains(t, storedOther, key)
	}
	adminInfo, ok := storedOther["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{"101"}, adminInfo["use_channel"])

	logs, total, err := model.GetUserLogs(7, model.LogFilter{Type: model.LogTypeError}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, logs, 1)
	assert.Zero(t, logs[0].ChannelId)
	assert.Empty(t, logs[0].ChannelName)
	userOther, err := common.StrToMap(logs[0].Other)
	require.NoError(t, err)
	assert.NotContains(t, userOther, "admin_info")
	for _, key := range []string{"channel_id", "channel_name", "channel_type"} {
		assert.NotContains(t, userOther, key)
	}
}

// TestRetriedAttemptErrorLogsStayAdminOnly pins that an attempt the request
// retried past is recorded for operators and hidden from the customer: the
// customer's log page must show only the attempt that ended the request.
func TestRetriedAttemptErrorLogsStayAdminOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousMainDatabaseType := common.MainDatabaseType()
	previousLogDatabaseType := common.LogDatabaseType()
	previousErrorLogEnabled := constant.ErrorLogEnabled
	previousCache, previousRedis := common.MemoryCacheEnabled, common.RedisEnabled

	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, database.AutoMigrate(&model.User{}, &model.Log{}, &model.Channel{}))
	model.DB, model.LOG_DB = database, database
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.MemoryCacheEnabled, common.RedisEnabled = false, false
	constant.ErrorLogEnabled = true
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetDatabaseTypes(previousMainDatabaseType, previousLogDatabaseType)
		common.MemoryCacheEnabled, common.RedisEnabled = previousCache, previousRedis
		constant.ErrorLogEnabled = previousErrorLogEnabled
		require.NoError(t, sqlDB.Close())
	})

	require.NoError(t, database.Create(&model.User{Id: 9, Username: "retry-owner", Group: "default"}).Error)
	for _, id := range []int{301, 302} {
		require.NoError(t, database.Create(&model.Channel{Id: id, Name: fmt.Sprintf("retry-channel-%d", id), Key: "fixture-key"}).Error)
	}
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	ctx.Set("id", 9)
	ctx.Set("token_name", "retry-token")
	ctx.Set("token_id", 12)
	ctx.Set("original_model", "gpt-test")
	ctx.Set("group", "default")
	ctx.Set("use_channel", []string{"301", "302"})
	common.SetContextKey(ctx, constant.ContextKeyRequestStartTime, time.Now())

	retried := types.NewOpenAIError(errors.New("upstream 502"), types.ErrorCodeBadResponseStatusCode, http.StatusBadGateway)
	processChannelError(ctx, types.ChannelError{ChannelId: 301, ChannelType: 1, ChannelName: "first"}, retried, nil, true)
	final := types.NewOpenAIError(errors.New("upstream 503"), types.ErrorCodeBadResponseStatusCode, http.StatusServiceUnavailable)
	processChannelError(ctx, types.ChannelError{ChannelId: 302, ChannelType: 1, ChannelName: "second"}, final, nil, false)

	userLogs, userTotal, err := model.GetUserLogs(9, model.LogFilter{Type: model.LogTypeError}, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), userTotal, "a customer sees only the attempt that ended the request")
	require.Len(t, userLogs, 1)
	assert.Zero(t, userLogs[0].ChannelId)
	assert.Contains(t, userLogs[0].Other, `"status_code":503`)
	assert.NotContains(t, userLogs[0].Content, "upstream")

	adminLogs, adminTotal, err := model.GetAllLogs(model.LogFilter{Type: model.LogTypeError}, 0, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(2), adminTotal, "operators keep every attempt")
	require.Len(t, adminLogs, 2)

	used, err := model.SumUsedQuota(model.LogTypeError, time.Now().Add(-time.Hour).Unix(), time.Now().Add(time.Hour).Unix(), "", 9, "", "", 0, "")
	require.NoError(t, err)
	assert.Equal(t, 0, used.Quota, "administrator-only rows carry no billing quota")
}
