package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every response names its request under Anthropic's header as well as the
// relay's own.
func TestRequestIdIsSentUnderAnthropicsHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(CORS(), RequestId())
	router.POST("/v1/messages", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/messages", nil))

	id := recorder.Header().Get(common.RequestIdKey)
	require.NotEmpty(t, id)
	assert.Equal(t, id, recorder.Header().Get("request-id"))
}
