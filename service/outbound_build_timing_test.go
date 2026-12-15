package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOutboundBuildTiming(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	_, ok := outboundBuildMilliseconds(c)
	assert.False(t, ok)

	stop := TimeOutboundBuild(c)
	time.Sleep(3 * time.Millisecond)
	stop()
	first, ok := outboundBuildMilliseconds(c)
	require.True(t, ok)
	assert.GreaterOrEqual(t, first, 3.0)

	// A retry's build keeps the first attempt's time.
	retry := TimeOutboundBuild(c)
	time.Sleep(2 * time.Millisecond)
	retry()
	again, _ := outboundBuildMilliseconds(c)
	assert.Equal(t, first, again)

	// Nil context, admin-only placement, and kept out of the pre-channel total.
	TimeOutboundBuild(nil)()
	other := model.NewLogOther()
	AppendRelayLogAdminInfo(c, nil, other)
	snapshot := other.Snapshot()
	adminInfo, ok := snapshot["admin_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, first, adminInfo["outbound_build_ms"])
	assert.NotContains(t, adminInfo, "pre_channel_ms")
	assert.NotContains(t, snapshot, "outbound_build_ms")
}

func TestUpstreamHTTPTime(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	client := server.Client()
	var first upstreamHTTPTime
	for i := 1; i <= 2; i++ {
		req, err := http.NewRequest(http.MethodGet, server.URL, nil)
		require.NoError(t, err)
		resp, err := DoUpstreamHTTP(c, client, req)
		require.NoError(t, err)
		_, err = io.Copy(io.Discard, resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		other := model.NewLogOther()
		AppendRelayLogAdminInfo(c, nil, other)
		snapshot := other.Snapshot()
		assert.NotContains(t, snapshot, upstreamHTTPKey)
		timing := snapshot["admin_info"].(map[string]any)[upstreamHTTPKey].(upstreamHTTPTime)
		require.NotNil(t, timing.ConnectionUS)
		require.NotNil(t, timing.FirstByteUS)
		assert.LessOrEqual(t, *timing.FirstByteUS, timing.ElapsedUS)
		assert.Equal(t, i, timing.Calls)
		require.NotNil(t, timing.Reused)
		assert.Equal(t, i == 2, *timing.Reused)
		assert.Equal(t, first.ElapsedUS, timing.PreviousUS)
		if i == 1 {
			first = timing
		}
	}
	assert.Equal(t, 1, first.Calls)
}
