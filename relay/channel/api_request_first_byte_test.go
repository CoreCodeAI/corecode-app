package channel

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func requestWithin(t *testing.T, limit time.Duration, upstream http.HandlerFunc) (*http.Response, error) {
	t.Helper()
	service.InitHttpClient()
	gin.SetMode(gin.TestMode)
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	req, err := newUpstreamRequest(c, server.URL, strings.NewReader(`{"stream":true}`))
	require.NoError(t, err)
	return doRequest(c, req, &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}, FirstByteTimeout: limit})
}

func TestUpstreamRequestStopsAtTheFirstByteTimeout(t *testing.T) {
	upstreamCanceled := make(chan struct{})
	_, err := requestWithin(t, 50*time.Millisecond, func(_ http.ResponseWriter, r *http.Request) {
		// The server watches for a closed connection only once the body is read.
		_, _ = io.ReadAll(r.Body)
		<-r.Context().Done()
		close(upstreamCanceled)
	})

	var apiErr *types.NewAPIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusGatewayTimeout, apiErr.StatusCode)
	assert.False(t, types.IsSkipRetryError(apiErr), "another channel can take over")
	assert.True(t, types.IsRecordErrorLog(apiErr), "the operator sees the attempt")
	select {
	case <-upstreamCanceled:
	case <-time.After(5 * time.Second):
		t.Fatal("the abandoned request kept running")
	}
}

func TestFirstByteTimeoutDoesNotCutAStartedStream(t *testing.T) {
	const limit = 200 * time.Millisecond
	resp, err := requestWithin(t, limit, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "first ")
		w.(http.Flusher).Flush()
		time.Sleep(2 * limit)
		_, _ = io.WriteString(w, "last")
	})
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "first last", string(body))
}
