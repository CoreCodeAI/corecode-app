package service

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResetStatusCode(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		statusCode       int
		statusCodeConfig string
		expectedCode     int
	}{
		{
			name:             "map string value",
			statusCode:       429,
			statusCodeConfig: `{"429":"503"}`,
			expectedCode:     503,
		},
		{
			name:             "map int value",
			statusCode:       429,
			statusCodeConfig: `{"429":503}`,
			expectedCode:     503,
		},
		{
			name:             "skip invalid string value",
			statusCode:       429,
			statusCodeConfig: `{"429":"bad-code"}`,
			expectedCode:     429,
		},
		{
			name:             "skip status code 200",
			statusCode:       200,
			statusCodeConfig: `{"200":503}`,
			expectedCode:     200,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			newAPIError := &types.NewAPIError{
				StatusCode: tc.statusCode,
			}
			ResetStatusCode(newAPIError, tc.statusCodeConfig)
			require.Equal(t, tc.expectedCode, newAPIError.StatusCode)
		})
	}
}

func TestRelayErrorHandlerTruncatesInvalidJSONBodyInLog(t *testing.T) {
	withDebugEnabled(t, false)

	body := strings.Repeat("b", common.LocalLogContentLimit+256)
	var logBuffer bytes.Buffer

	common.LogWriterMu.Lock()
	oldWriter := gin.DefaultErrorWriter
	gin.DefaultErrorWriter = &logBuffer
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultErrorWriter = oldWriter
		common.LogWriterMu.Unlock()
	})

	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(relayErrorContext(""), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, "bad response status code 500", newAPIError.Error())
	require.Contains(t, logBuffer.String(), "[truncated")
	require.Contains(t, logBuffer.String(), fmt.Sprintf("original_length=%d", len(body)))
	require.NotContains(t, logBuffer.String(), strings.Repeat("b", common.LocalLogContentLimit+1))
}

func TestRelayErrorHandlerKeepsStructuredErrorMessage(t *testing.T) {
	message := strings.Repeat("c", common.LocalLogContentLimit+256)
	body := `{"message":"` + message + `"}`
	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(relayErrorContext(""), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, message, newAPIError.Error())
}

func TestRelayErrorHandlerKeepsOpenAIErrorMessage(t *testing.T) {
	message := strings.Repeat("d", common.LocalLogContentLimit+256)
	body := `{"error":{"message":"` + message + `","type":"server_error","code":"server_error"}}`
	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(relayErrorContext(""), resp, false)

	require.NotNil(t, newAPIError)
	require.Equal(t, message, newAPIError.Error())
}

func TestRelayErrorHandlerKeepsInvalidJSONBodyInDebugLog(t *testing.T) {
	withDebugEnabled(t, true)

	body := strings.Repeat("e", common.LocalLogContentLimit+256)
	var logBuffer bytes.Buffer

	common.LogWriterMu.Lock()
	oldWriter := gin.DefaultErrorWriter
	gin.DefaultErrorWriter = &logBuffer
	common.LogWriterMu.Unlock()
	t.Cleanup(func() {
		common.LogWriterMu.Lock()
		gin.DefaultErrorWriter = oldWriter
		common.LogWriterMu.Unlock()
	})

	resp := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	newAPIError := RelayErrorHandler(relayErrorContext(""), resp, false)

	require.NotNil(t, newAPIError)
	require.NotContains(t, logBuffer.String(), "[truncated")
	require.Contains(t, logBuffer.String(), body)
}

// relayErrorContext is a relay request whose reader states language through
// Accept-Language, or none when language is empty.
func relayErrorContext(language string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	if language != "" {
		c.Request.Header.Set("Accept-Language", language)
	}
	return c
}

func withDebugEnabled(t *testing.T, enabled bool) {
	t.Helper()

	oldDebug := common.DebugEnabled
	common.DebugEnabled = enabled
	t.Cleanup(func() {
		common.DebugEnabled = oldDebug
	})
}

// A rate-limit or overload answer repeats the upstream's Retry-After, never
// one from an error the request did not end with, and never over the relay's.
func TestWriteUpstreamRetryAfter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := func(status int, retryAfter string) *http.Response {
		header := http.Header{}
		if retryAfter != "" {
			header.Set("Retry-After", retryAfter)
		}
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(`{"type":"error","error":{"type":"rate_limit_error","message":"slow down"}}`))}
	}
	for _, tc := range []struct {
		name        string
		upstream    *http.Response
		finalStatus int
		relaySet    string
		want        string
	}{
		{"upstream 429", upstream(http.StatusTooManyRequests, "17"), http.StatusTooManyRequests, "", "17"},
		{"private text", upstream(503, "17 (private-pool)"), 503, "", ""},
		{"HTTP date", upstream(503, "Wed, 16 Dec 2026 08:30:00 GMT"), 503, "", "Wed, 16 Dec 2026 08:30:00 GMT"},
		{"upstream 529", upstream(529, "3"), 529, "", "3"},
		{"final error is not a rate limit", upstream(http.StatusTooManyRequests, "17"), http.StatusBadRequest, "", ""},
		{"relay's own value wins", upstream(http.StatusTooManyRequests, "17"), http.StatusTooManyRequests, "1", "1"},
		{"upstream sent none", upstream(http.StatusTooManyRequests, ""), http.StatusTooManyRequests, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			if tc.relaySet != "" {
				c.Header("Retry-After", tc.relaySet)
			}
			RelayErrorHandler(c, tc.upstream, false)
			WriteUpstreamRetryAfter(c, tc.finalStatus)
			assert.Equal(t, tc.want, recorder.Header().Get("Retry-After"))
		})
	}
}

func TestPublicRelayErrorPreservesRecoveryHintsAndLocalIDs(t *testing.T) {
	require.NoError(t, i18n.Init())
	c := relayErrorContext("en")
	c.Set(common.RequestIdKey, "cc-id")
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{503, `{"error":{"message":"private-group (request id: private-id)","type":"new_api_error","code":"model_not_found"}}`, "temporarily unavailable"},
		{404, `{"error":{"message":"private-thread","details":{"error_code":"thread_not_found"}}}`, "CoreCode"},
		{400, "{\"error\":\"private-group: Invalid `signature` in `thinking` block\"}", "/clear"},
		{400, `{"error":{"message":"private-input","code":"context_length_exceeded"}}`, "too large"},
	} {
		err := RelayErrorHandler(c, &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, true)
		claude := PublicRelayError(c, err).ToClaudeError()
		chat := PublicOpenAIError(c, err)
		assert.Contains(t, claude.Message, tc.want)
		assert.NotContains(t, claude.Message, "private-")
		assert.Equal(t, claude.Message+" (request id: cc-id)", chat.Message)
		assert.Contains(t, err.Error(), "private-", "operator detail remains available")
		if tc.status == 404 {
			require.NotNil(t, claude.Details)
			assert.Equal(t, "thread_not_found", claude.Details.ErrorCode)
		}
	}
	const delta = `{"type":"response.output_text.delta","delta":"private-group error failed"}`
	assert.Equal(t, delta, PublicStreamEvent(c, delta))
	assert.NotContains(t, PublicStreamEvent(nil, `{"type":"error","message":"private-id"}`), "private-id")
}
