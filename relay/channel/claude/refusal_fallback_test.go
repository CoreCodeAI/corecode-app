package claude

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// serveFallbackModels points the model package at a database whose group serves
// these models on one channel, which is what the fallback decision reads.
func serveFallbackModels(t *testing.T, models ...string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}))
	previous, previousCache := model.DB, common.MemoryCacheEnabled
	model.DB, common.MemoryCacheEnabled = db, true
	t.Cleanup(func() { model.DB, common.MemoryCacheEnabled = previous, previousCache })
	channel := model.Channel{Id: 200, Name: "pool", Key: "k", Status: common.ChannelStatusEnabled, Models: strings.Join(models, ","), Group: "default"}
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, channel.AddAbilities(nil))
	model.InitChannelCache()
}

func enableRefusalFallback(t *testing.T) {
	t.Helper()
	previous := *operation_setting.GetRefusalFallbackSetting()
	t.Cleanup(func() { *operation_setting.GetRefusalFallbackSetting() = previous })
	setting := previous
	setting.Enabled = true
	*operation_setting.GetRefusalFallbackSetting() = setting
}

func fallbackStreamContext(t *testing.T) (*gin.Context, *httptest.ResponseRecorder, *relaycommon.RelayInfo, *ClaudeResponseInfo) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	info := &relaycommon.RelayInfo{
		RelayFormat:     types.RelayFormatClaude,
		OriginModelName: "claude-opus-5-5",
		UsingGroup:      "default",
		TokenGroup:      "default",
		IsStream:        true,
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelId: 200, UpstreamModelName: "claude-opus-5-5"},
		StreamStatus:    relaycommon.NewStreamStatus(),
	}
	service.ArmRefusalFallback(c, info)
	return c, recorder, info, &ClaudeResponseInfo{Usage: &dto.Usage{}}
}

// feedStream drives the gate over a stream, writing the events it releases,
// and reports the fallback error if one was raised.
func feedStream(t *testing.T, c *gin.Context, info *relaycommon.RelayInfo, state *ClaudeResponseInfo, events []string) *types.NewAPIError {
	t.Helper()
	gate := newRefusalFallbackGate(c, info)
	for _, event := range events {
		released, fallbackErr := gate.feed(c, info, event)
		if fallbackErr != nil {
			return fallbackErr
		}
		for _, item := range released {
			require.Nil(t, HandleStreamResponseData(c, info, state, item))
		}
	}
	for _, item := range gate.drain() {
		require.Nil(t, HandleStreamResponseData(c, info, state, item))
	}
	return nil
}

const (
	fallbackMessageStart = `{"type":"message_start","message":{"id":"msg_1","model":"claude-opus-5-5","usage":{"input_tokens":10,"output_tokens":0}}}`
	fallbackPing         = `{"type":"ping"}`
	fallbackTextStart    = `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`
	fallbackTextDelta    = `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}`
	fallbackStop         = `{"type":"message_stop"}`
)

func refusalDelta(category string) string {
	if category == "" {
		return `{"type":"message_delta","delta":{"stop_reason":"refusal"},"usage":{"output_tokens":0}}`
	}
	return `{"type":"message_delta","delta":{"stop_reason":"refusal","stop_details":{"type":"refusal","category":"` + category + `"}},"usage":{"output_tokens":0}}`
}

// A refusal that arrives before any output is replaced by another model's
// answer, so none of the refused attempt may reach the client.
func TestStreamRefusalBeforeOutputIsHeldBack(t *testing.T) {
	enableRefusalFallback(t)
	serveFallbackModels(t, "claude-opus-5-5", "claude-opus-5", "claude-opus-4-8")

	c, recorder, info, state := fallbackStreamContext(t)
	fallbackErr := feedStream(t, c, info, state, []string{fallbackMessageStart, fallbackPing, refusalDelta("bio"), fallbackStop})

	require.NotNil(t, fallbackErr, "a refusal another model can answer stops the attempt")
	assert.Equal(t, types.ErrorCodeUpstreamRefusalFallback, fallbackErr.GetErrorCode())
	assert.Empty(t, recorder.Body.String(), "the client must not see the refused attempt, not even its message_start")
}

// The hold ends at the first content event, and every held event is delivered
// in the order the upstream sent it.
func TestStreamAnswerReleasesHeldEventsInOrder(t *testing.T) {
	enableRefusalFallback(t)
	serveFallbackModels(t, "claude-opus-5-5", "claude-opus-5", "claude-opus-4-8")

	gated, gatedRecorder, gatedInfo, gatedState := fallbackStreamContext(t)
	events := []string{fallbackMessageStart, fallbackPing, fallbackTextStart, fallbackTextDelta, `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":5}}`, fallbackStop}
	require.Nil(t, feedStream(t, gated, gatedInfo, gatedState, events))

	// The same stream without the gate: an answer must reach the client
	// byte for byte as it does today.
	plain, plainRecorder, plainInfo, plainState := fallbackStreamContext(t)
	plainInfo.OriginModelName = "claude-haiku-5-5" // no chain, so nothing is held
	for _, event := range events {
		require.Nil(t, HandleStreamResponseData(plain, plainInfo, plainState, event))
	}

	assert.Equal(t, plainRecorder.Body.String(), gatedRecorder.Body.String(),
		"a held-back answer is delivered unchanged")
	assert.Contains(t, gatedRecorder.Body.String(), "message_start")
	assert.Contains(t, gatedRecorder.Body.String(), "hello")
}

// A refusal no model may answer is the customer's to see, exactly as before.
func TestStreamRefusalWithoutFallbackIsDelivered(t *testing.T) {
	enableRefusalFallback(t)
	serveFallbackModels(t, "claude-opus-5-5", "claude-opus-5", "claude-opus-4-8")

	for _, category := range []string{"reasoning_extraction", "general_harms"} {
		t.Run(category, func(t *testing.T) {
			c, recorder, info, state := fallbackStreamContext(t)
			fallbackErr := feedStream(t, c, info, state, []string{fallbackMessageStart, refusalDelta(category), fallbackStop})

			require.Nil(t, fallbackErr, "no model answers this category, so the refusal stands")
			body := recorder.Body.String()
			assert.Contains(t, body, "message_start", "the held events are delivered")
			assert.Contains(t, body, "refusal")
			assert.Contains(t, body, category)
		})
	}
}

// A model whose chain the groups cannot serve delivers its refusal rather than
// failing the request.
func TestStreamRefusalDeliveredWhenNoFallbackModelIsServed(t *testing.T) {
	enableRefusalFallback(t)
	serveFallbackModels(t, "claude-opus-5-5") // neither opus-5 nor opus-4-8

	c, recorder, info, state := fallbackStreamContext(t)
	require.Nil(t, feedStream(t, c, info, state, []string{fallbackMessageStart, refusalDelta("bio"), fallbackStop}))
	assert.Contains(t, recorder.Body.String(), "refusal")
}

// Nothing is held back while the feature is off, or for a model with no chain.
func TestStreamIsNotHeldBackWithoutAFallback(t *testing.T) {
	serveFallbackModels(t, "claude-opus-5-5", "claude-opus-5")

	t.Run("feature off", func(t *testing.T) {
		c, recorder, info, state := fallbackStreamContext(t)
		gate := newRefusalFallbackGate(c, info)
		assert.False(t, gate.armed)
		released, fallbackErr := gate.feed(c, info, fallbackMessageStart)
		require.Nil(t, fallbackErr)
		require.Len(t, released, 1, "an unarmed gate passes every event straight through")
		require.Nil(t, HandleStreamResponseData(c, info, state, released[0]))
		assert.Contains(t, recorder.Body.String(), "message_start")
	})

	t.Run("model with no chain", func(t *testing.T) {
		enableRefusalFallback(t)
		c, _, _, _ := fallbackStreamContext(t)
		haiku, _ := gin.CreateTestContext(httptest.NewRecorder())
		haiku.Request = c.Request
		info := &relaycommon.RelayInfo{OriginModelName: "claude-haiku-5-5", TokenGroup: "default", IsStream: true}
		service.ArmRefusalFallback(haiku, info)
		assert.False(t, newRefusalFallbackGate(haiku, info).armed)
	})

	t.Run("caller that cannot ask another model", func(t *testing.T) {
		enableRefusalFallback(t)
		// A channel test or a Responses WebSocket turn runs the same handler
		// without arming the fallback, so it receives the refusal itself.
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		info := &relaycommon.RelayInfo{OriginModelName: "claude-opus-5-5", TokenGroup: "default", IsStream: true}
		assert.False(t, newRefusalFallbackGate(c, info).armed)
	})

	t.Run("channel that forwards the received body", func(t *testing.T) {
		enableRefusalFallback(t)
		c, _, info, _ := fallbackStreamContext(t)
		info.ChannelSetting.PassThroughBodyEnabled = true
		assert.False(t, newRefusalFallbackGate(c, info).armed, "the resent body would still name the refused model")
	})
}

// The whole-response path refuses the same way: nothing is written, and the
// relay asks the next model.
func TestWholeResponseRefusalRaisesTheFallback(t *testing.T) {
	enableRefusalFallback(t)
	serveFallbackModels(t, "claude-opus-5-5", "claude-opus-5", "claude-opus-4-8")

	c, _, info, _ := fallbackStreamContext(t)
	info.IsStream = false
	category := "bio"
	response := &dto.ClaudeResponse{
		Type:        "message",
		Model:       "claude-opus-5-5",
		StopReason:  "refusal",
		StopDetails: &dto.ClaudeStopDetails{Type: "refusal", Category: &category},
	}
	fallbackErr := planRefusalFallback(c, info, response)
	require.NotNil(t, fallbackErr)
	assert.Equal(t, types.ErrorCodeUpstreamRefusalFallback, fallbackErr.GetErrorCode())

	// An answer, and a refusal no model answers, both pass through untouched.
	assert.Nil(t, planRefusalFallback(c, info, &dto.ClaudeResponse{Type: "message", StopReason: "end_turn"}))
	refusalExtraction := "reasoning_extraction"
	assert.Nil(t, planRefusalFallback(c, info, &dto.ClaudeResponse{
		Type: "message", StopReason: "refusal",
		StopDetails: &dto.ClaudeStopDetails{Type: "refusal", Category: &refusalExtraction},
	}))
}

// A stream that ends before an answer or a refusal still delivers what it sent.
func TestStreamThatEndsEarlyDeliversHeldEvents(t *testing.T) {
	enableRefusalFallback(t)
	serveFallbackModels(t, "claude-opus-5-5", "claude-opus-5")
	c, _, info, _ := fallbackStreamContext(t)
	gate := newRefusalFallbackGate(c, info)
	for _, event := range []string{fallbackMessageStart, fallbackPing} {
		released, fallbackErr := gate.feed(c, info, event)
		require.Nil(t, fallbackErr)
		require.Empty(t, released)
	}
	assert.Equal(t, []string{fallbackMessageStart, fallbackPing}, gate.drain())
	assert.Empty(t, gate.drain(), "held events are delivered once")
}
