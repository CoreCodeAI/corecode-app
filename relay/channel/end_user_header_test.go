package channel

import (
	"net/http"
	"net/http/httptest"
	"testing"

	common2 "github.com/QuantumNous/new-api/common"
	appconstant "github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func endUserRelayContext(endUser string) *gin.Context {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	if endUser != "" {
		ctx.Request.Header.Set(service.EndUserHeader, endUser)
	}
	common2.SetContextKey(ctx, appconstant.ContextKeyUserId, 42)
	return ctx
}

func endUserRelayInfo(header string, overrides map[string]any) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		HeadersOverride:      overrides,
		ChannelOtherSettings: dto.ChannelOtherSettings{EndUserHeader: header},
	}}
}

func TestEndUserHeaderSendsCoreCodesID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := endUserRelayContext("alice")
	want := service.UpstreamEndUser(ctx)

	headers, err := processHeaderOverride(endUserRelayInfo("X-End-User", nil), ctx)
	require.NoError(t, err)
	require.Equal(t, want, headers["x-end-user"], "the upstream gets CoreCode's id, not the customer's value")
	require.NotEqual(t, "alice", headers["x-end-user"])

	headers, err = processHeaderOverride(endUserRelayInfo("X-Pool-End-User", nil), ctx)
	require.NoError(t, err)
	require.Equal(t, want, headers["x-pool-end-user"], "an upstream may name its own header")
	require.NotContains(t, headers, "x-end-user")

	headers, err = processHeaderOverride(endUserRelayInfo("X-End-User", map[string]any{"X-End-User": "forged"}), ctx)
	require.NoError(t, err)
	require.Equal(t, want, headers["x-end-user"], "a channel override cannot replace the id")
}

func TestEndUserHeaderIsNotPassedThrough(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, rule := range []string{"*", "re:(?i)^x-"} {
		ctx := endUserRelayContext("alice")
		ctx.Request.Header.Set("X-App", "cli")
		headers, err := processHeaderOverride(endUserRelayInfo("", map[string]any{rule: ""}), ctx)
		require.NoError(t, err)
		require.Equal(t, "cli", headers["x-app"], rule)
		require.NotContains(t, headers, "x-end-user", "a channel without the setting never sees the customer's end user (%s)", rule)
	}
}

func TestEndUserHeaderSkipsRequestsWithoutAClient(t *testing.T) {
	gin.SetMode(gin.TestMode)
	info := endUserRelayInfo("X-End-User", nil)
	info.IsChannelTest = true
	headers, err := processHeaderOverride(info, endUserRelayContext("alice"))
	require.NoError(t, err)
	require.NotContains(t, headers, "x-end-user")

	headers, err = processHeaderOverride(&relaycommon.RelayInfo{}, endUserRelayContext("alice"))
	require.NoError(t, err, "no channel meta, no panic")
	require.Empty(t, headers)
}

func TestValidateEndUserHeader(t *testing.T) {
	for _, name := range []string{"", "X-End-User", "X-Pool_End-User"} {
		require.NoError(t, (&dto.ChannelOtherSettings{EndUserHeader: name}).ValidateEndUserHeader(), name)
	}
	for _, name := range []string{" X-End-User", "X End", "x-api-key", "Authorization", "anthropic-beta", "X:End"} {
		require.Error(t, (&dto.ChannelOtherSettings{EndUserHeader: name}).ValidateEndUserHeader(), name)
	}
}
