package helper

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestResponseHasOutput(t *testing.T) {
	newContext := func() *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		return c
	}

	t.Run("nothing written", func(t *testing.T) {
		require.False(t, ResponseHasOutput(newContext()))
	})
	t.Run("pings only", func(t *testing.T) {
		c := newContext()
		stop := StartStreamKeepAlive(c, time.Millisecond)
		defer stop()
		require.Eventually(t, c.Writer.Written, time.Second, time.Millisecond)
		// The pinger is still running, so a ping may land beside any read.
		for range 200 {
			require.False(t, ResponseHasOutput(c))
		}
	})
	t.Run("output after pings", func(t *testing.T) {
		c := newContext()
		SetEventStreamHeaders(c)
		require.NoError(t, PingData(c))
		require.False(t, ResponseHasOutput(c))
		require.NoError(t, StringData(c, "text"))
		require.True(t, ResponseHasOutput(c))
		require.NoError(t, PingData(c))
		require.True(t, ResponseHasOutput(c))
	})
	t.Run("output without pings", func(t *testing.T) {
		c := newContext()
		require.NoError(t, StringData(c, "text"))
		require.True(t, ResponseHasOutput(c))
	})
	t.Run("headers alone", func(t *testing.T) {
		c := newContext()
		c.Writer.WriteHeader(http.StatusBadRequest)
		c.Writer.WriteHeaderNow()
		require.True(t, ResponseHasOutput(c))
	})
}
