package middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A request no channel of its groups can ever take is answered with a 4xx
// that says what to change, never a 503 a client retries: a model only other
// groups serve names the groups the user may switch to, and a model sent to
// an endpoint its channels do not serve is a 400. An outage keeps the 503.
func TestDistributeExplainsModelsTheRequestCannotReach(t *testing.T) {
	require.NoError(t, i18n.Init())
	previousDB, previousMain, previousLog := model.DB, common.MainDatabaseType(), common.LogDatabaseType()
	previousPath, previousMaster := common.SQLitePath, common.IsMasterNode
	previousCache, previousRedis := common.MemoryCacheEnabled, common.RedisEnabled
	previousUsable, previousAuto := setting.UserUsableGroups2JSONString(), setting.AutoGroups2JsonString()
	previousRatio := ratio_setting.GroupRatio2JSONString()
	common.SQLitePath, common.IsMasterNode, common.RedisEnabled = t.TempDir()+"/unservable-model.db", false, false
	t.Setenv("SQL_DSN", "")
	require.NoError(t, model.InitDB())
	database := model.DB
	require.NoError(t, database.AutoMigrate(&model.Channel{}, &model.Ability{}, &model.Log{}, &model.User{}))
	previousLogDB, previousErrorLog := model.LOG_DB, constant.ErrorLogEnabled
	model.LOG_DB, constant.ErrorLogEnabled = database, true
	t.Cleanup(func() {
		model.DB = previousDB
		model.LOG_DB, constant.ErrorLogEnabled = previousLogDB, previousErrorLog
		common.SetDatabaseTypes(previousMain, previousLog)
		common.SQLitePath, common.IsMasterNode = previousPath, previousMaster
		common.MemoryCacheEnabled, common.RedisEnabled = previousCache, previousRedis
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousUsable))
		require.NoError(t, setting.UpdateAutoGroupsByJsonString(previousAuto))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(previousRatio))
		if previousDB != nil {
			model.InitChannelCache()
		}
		sqlDB, err := database.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
	})

	// The user may use claude and gpt; welfare is usable too but is not in
	// the auto list; staff is a group the user may not use.
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"claude":"","gpt":"","video":"","welfare":"","auto":""}`))
	require.NoError(t, setting.UpdateAutoGroupsByJsonString(`["claude","gpt","video"]`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"claude":1,"gpt":1,"video":1,"welfare":0.5,"staff":1}`))

	// A video model is served by a task plugin, in a group of its own.
	videoPlugin, err := jsplugin.DefaultRegistry.Register(`export const meta = {apiVersion: 1, key: "unservable-video", name: "Video", version: "1.0.0", author: {name: "Test"}, models: ["video-model"], fetchMode: "per_task"};
export function buildSubmitRequest(ctx) { return {url: ctx.baseUrl + "/submit"}; }
export function parseSubmitResponse(ctx, resp) { return {taskId: "id"}; }
export function buildQueryRequest(ctx) { return {url: ctx.baseUrl + "/query"}; }
export function parseTaskResult() { return {status: "SUCCESS"}; }`, jsplugin.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = jsplugin.DefaultRegistry.Unregister(videoPlugin.Meta.Key) })
	video := &model.Channel{Type: constant.ChannelTypeTaskPlugin, Status: common.ChannelStatusEnabled, Name: "video", Key: "video-key", Group: "video", Models: "video-model"}
	video.SetSetting(dto.ChannelSettings{TaskPluginKey: "unservable-video"})
	require.NoError(t, video.Insert())

	chatOnly := &model.Channel{Type: constant.ChannelTypeAdvancedCustom, Status: common.ChannelStatusEnabled, Name: "chat-only", Key: "chat-only-key", Group: "gpt", Models: "chat-only-model"}
	chatOnly.SetOtherSettings(dto.ChannelOtherSettings{AdvancedCustom: &dto.AdvancedCustomConfig{
		Routes: []dto.AdvancedCustomRoute{{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions"}},
	}})
	// A session-exclusive channel owns its conversations.
	exclusive := &model.Channel{Type: constant.ChannelTypeAnthropic, Status: common.ChannelStatusEnabled, Name: "exclusive", Key: "exclusive-key", Group: "exclusive", Models: "claude-opus-5-5"}
	exclusive.SetSetting(dto.ChannelSettings{SessionExclusive: true})
	// A Claude Code conversation with signed thinking in its history.
	const signedConversation = `{"model":"claude-opus-5-5","max_tokens":16,"metadata":{"user_id":"{\"device_id\":\"d\",\"account_uuid\":\"\",\"session_id\":\"5f0c1f4e-8f0b-4a52-9a53-0d6f3b1c2a77\"}"},"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":[{"type":"thinking","thinking":"x","signature":"sig"},{"type":"text","text":"hello"}]},{"role":"user","content":"go on"}]}`
	const newConversation = `{"model":"claude-opus-5-5","max_tokens":16,"metadata":{"user_id":"{\"device_id\":\"d\",\"account_uuid\":\"\",\"session_id\":\"0b7d9c52-3e1a-4c7e-8a44-6f1f2d9e5b10\"}"},"messages":[{"role":"user","content":"hi"}]}`
	for _, channel := range []*model.Channel{
		exclusive,
		{Type: constant.ChannelTypeAnthropic, Status: common.ChannelStatusEnabled, Name: "claude", Key: "claude-key", Group: "claude", Models: "claude-opus-5-5"},
		{Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "gpt", Key: "gpt-key", Group: "gpt", Models: "gpt-6.1-sol"},
		{Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "welfare", Key: "welfare-key", Group: "welfare,staff", Models: "gpt-5.6-sol"},
		{Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusEnabled, Name: "staff", Key: "staff-key", Group: "staff", Models: "internal-model"},
		{Type: constant.ChannelTypeOpenAI, Status: common.ChannelStatusAutoDisabled, Name: "down", Key: "down-key", Group: "gpt", Models: "gpt-6-astra"},
		chatOnly,
	} {
		require.NoError(t, channel.Insert())
	}

	for _, memoryCache := range []bool{false, true} {
		common.MemoryCacheEnabled = memoryCache
		model.InitChannelCache()
		for _, tc := range []struct {
			name, group, path, model, lang string
			wantStatus                     int
			// wantMessage is a fragment of the error message; recorded is
			// whether the refusal is written as a no_channel error log.
			wantMessage string
			recorded    bool
			// inOtherGroups marks a refusal that names the groups serving the
			// model, which carries its own error code.
			inOtherGroups bool
			// body replaces the one-message request.
			body string
			// wantLog is the log's content when it is not a no_channel log.
			wantLog string
		}{
			{name: "conversation in the group that served it", group: "claude", path: "/v1/messages", model: "claude-opus-5-5", body: signedConversation, wantStatus: http.StatusNoContent},
			{name: "the same conversation after its key moved to a group with an exclusive channel", group: "exclusive", path: "/v1/messages", model: "claude-opus-5-5", body: signedConversation,
				wantStatus: http.StatusBadRequest, wantMessage: "Start a new conversation (run /clear in Claude Code) and try again.", recorded: true,
				wantLog: "status_code=400, new_conversation_required: signed history has no owning channel in group exclusive"},
			{name: "the same conversation, in Chinese", group: "exclusive", path: "/v1/messages", model: "claude-opus-5-5", lang: "zh-CN", body: signedConversation,
				wantStatus: http.StatusBadRequest, wantMessage: "请新建会话（Claude Code 中输入 /clear）后重试", recorded: true,
				wantLog: "status_code=400, new_conversation_required: signed history has no owning channel in group exclusive"},
			{name: "a new conversation in that group", group: "exclusive", path: "/v1/messages", model: "claude-opus-5-5", body: newConversation, wantStatus: http.StatusNoContent},
			{name: "gpt model on a claude key, messages", group: "claude", path: "/v1/messages", model: "gpt-6.1-sol",
				wantStatus: http.StatusNotFound, wantMessage: "model: gpt-6.1-sol. This key's group claude does not offer model gpt-6.1-sol. Groups that offer it: gpt.", recorded: true, inOtherGroups: true},
			{name: "gpt model on a claude key, responses", group: "claude", path: "/v1/responses", model: "gpt-6.1-sol",
				wantStatus: http.StatusNotFound, wantMessage: "Groups that offer it: gpt. Use a key of one of those groups, or change this key's group, on the API keys page of the console (https://corecode.live/keys)", recorded: true, inOtherGroups: true},
			{name: "gpt model on a claude key, in Chinese", group: "claude", path: "/v1/responses", model: "gpt-6.1-sol", lang: "zh-CN",
				wantStatus: http.StatusNotFound, wantMessage: "这个密钥的分组 claude 不提供模型 gpt-6.1-sol，提供它的分组：gpt。请在控制台密钥页（https://corecode.live/keys）换用其中一个分组的密钥，或把这个密钥的分组改成其中之一", recorded: true, inOtherGroups: true},
			{name: "model outside the auto list names its usable group", group: "auto", path: "/v1/responses", model: "gpt-5.6-sol",
				wantStatus: http.StatusNotFound, wantMessage: "This key's group auto does not offer model gpt-5.6-sol. Groups that offer it: welfare.", recorded: true, inOtherGroups: true},
			{name: "model only a group the user may not use serves", group: "gpt", path: "/v1/responses", model: "internal-model",
				wantStatus: http.StatusNotFound, wantMessage: "Model internal-model does not exist or has been retired", recorded: true},
			{name: "unlisted model, in Traditional Chinese", group: "gpt", path: "/v1/responses", model: "gpt-9", lang: "zh-TW",
				wantStatus: http.StatusNotFound, wantMessage: "模型 gpt-9 不存在或已下線，請檢查模型名稱；GET /v1/models 列出這個金鑰能用的模型。CoreCode 提供的全部模型：https://corecode.live/model/"},
			{name: "model on an endpoint its channel does not serve", group: "auto", path: "/v1/messages", model: "chat-only-model",
				wantStatus: http.StatusBadRequest, wantMessage: "Model chat-only-model is not served on /v1/messages", recorded: true},
			{name: "video model on a gpt key names the endpoint and the group", group: "gpt", path: "/v1/chat/completions", model: "video-model",
				wantStatus: http.StatusNotFound, wantMessage: "Model video-model is a video (asynchronous) model: submit it as a task with POST /v1/videos, not /v1/chat/completions (https://corecode.live/docs/api/videos/). This key's group gpt does not offer it. Groups that offer it: video.", recorded: true, inOtherGroups: true},
			{name: "video model on a gpt key, in Chinese", group: "gpt", path: "/v1/chat/completions", model: "video-model", lang: "zh-CN",
				wantStatus: http.StatusNotFound, wantMessage: "模型 video-model 是视频（异步生成）模型，要用 POST /v1/videos 提交任务，不能走 /v1/chat/completions", recorded: true, inOtherGroups: true},
			{name: "video model on an auto key that includes the video group", group: "auto", path: "/v1/chat/completions", model: "video-model",
				wantStatus: http.StatusBadRequest, wantMessage: "Model video-model generates asynchronously and is not served on /v1/chat/completions. Submit it as a task; a video model takes POST /v1/videos", recorded: true},
			{name: "every channel of the model is down", group: "gpt", path: "/v1/responses", model: "gpt-6-astra",
				wantStatus: http.StatusServiceUnavailable, wantMessage: "CoreCode cannot serve model gpt-6-astra right now.", recorded: true},
			{name: "unlisted model", group: "gpt", path: "/v1/responses", model: "gpt-9",
				wantStatus: http.StatusNotFound, wantMessage: "Model gpt-9 does not exist or has been retired. Check the model name; GET /v1/models lists the models this key can use. Every model CoreCode offers: https://corecode.live/model/"},
			{name: "served model through auto", group: "auto", path: "/v1/chat/completions", model: "chat-only-model", wantStatus: http.StatusNoContent},
			{name: "served model", group: "gpt", path: "/v1/responses", model: "gpt-6.1-sol", wantStatus: http.StatusNoContent},
		} {
			t.Run(fmt.Sprintf("memory_cache=%t/%s", memoryCache, tc.name), func(t *testing.T) {
				require.NoError(t, database.Where("1 = 1").Delete(&model.Log{}).Error)
				router := gin.New()
				router.POST(tc.path, RequestId(), func(c *gin.Context) {
					common.SetContextKey(c, constant.ContextKeyUsingGroup, tc.group)
					common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
					common.SetContextKey(c, constant.ContextKeyUserId, 9101)
					common.SetContextKey(c, constant.ContextKeyTokenId, 9102)
				}, Distribute(), func(c *gin.Context) {
					c.Status(http.StatusNoContent)
				})
				body := []byte(fmt.Sprintf(`{"model":%q,"max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`, tc.model))
				if tc.body != "" {
					body = []byte(tc.body)
				}
				request := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewReader(body))
				request.Header.Set("Content-Type", "application/json")
				if tc.lang != "" {
					request.Header.Set("Accept-Language", tc.lang)
				}
				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, request)

				require.Equal(t, tc.wantStatus, recorder.Code, recorder.Body.String())
				if tc.wantStatus == http.StatusNoContent {
					return
				}
				var answer struct {
					Error struct {
						Message string `json:"message"`
						Type    string `json:"type"`
						Code    string `json:"code"`
					} `json:"error"`
				}
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &answer), recorder.Body.String())
				assert.Contains(t, answer.Error.Message, tc.wantMessage)
				assert.NotContains(t, answer.Error.Message, "staff", "a group the user may not use is never named")
				switch {
				case tc.path == "/v1/messages" && tc.wantStatus == http.StatusNotFound:
					assert.Equal(t, "not_found_error", answer.Error.Type)
				case tc.wantStatus == http.StatusNotFound && tc.inOtherGroups:
					assert.Equal(t, "model_not_in_group", answer.Error.Code)
				case tc.wantStatus == http.StatusNotFound:
					assert.Equal(t, "model_not_found", answer.Error.Code)
				case tc.path == "/v1/messages" && tc.wantStatus == http.StatusBadRequest:
					// Anthropic's body has no code; the type says what failed.
					assert.Equal(t, "invalid_request_error", answer.Error.Type)
				case tc.wantStatus == http.StatusBadRequest:
					assert.Equal(t, "model_wrong_endpoint", answer.Error.Code)
				}

				var logs []model.Log
				require.NoError(t, database.Find(&logs).Error)
				if !tc.recorded {
					assert.Empty(t, logs)
					return
				}
				require.Len(t, logs, 1)
				if tc.wantLog != "" {
					assert.Equal(t, tc.wantLog, logs[0].Content)
					assert.Contains(t, logs[0].Other, `"error_code":"new_conversation_required"`)
					return
				}
				assert.Equal(t, model.NoChannelErrorContent(tc.wantStatus, tc.group), logs[0].Content)
				assert.Contains(t, logs[0].Other, `"error_code":"no_channel"`)
			})
		}
	}
}
