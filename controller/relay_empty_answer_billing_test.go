package controller

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const emptyAnswerMessage = "The answer was empty, so nothing was charged"

// An OpenAI-type channel that reports usage for an answer without a word is
// free for a Chat Completions client and for a Messages client. The client still
// receives the end of the stream, so it does not ask again.
func TestRelayChargesNothingForAnEmptyChatAnswer(t *testing.T) {
	const (
		role  = `{"id":"c1","choices":[{"index":0,"delta":{"role":"assistant","content":""}}]}`
		text  = `{"id":"c1","choices":[{"index":0,"delta":{"content":"hello"}}]}`
		stop  = `{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`
		limit = `{"id":"c1","choices":[{"index":0,"delta":{},"finish_reason":"length"}]}`
		usage = `{"id":"c1","choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":0,"total_tokens":1000}}`
	)
	for _, client := range []struct{ path, ending string }{
		{"/v1/chat/completions", "[DONE]"},
		{"/v1/messages", "message_stop"},
	} {
		for _, tc := range []struct {
			name      string
			chunks    []string
			maxTokens int
			quota     int
		}{
			{name: "usage alone", chunks: []string{usage}, maxTokens: 16},
			{name: "stop without a word", chunks: []string{role, stop, usage}, maxTokens: 16},
			{name: "text", chunks: []string{role, text, stop, usage}, maxTokens: 16, quota: 1000},
			{name: "limit reached", chunks: []string{role, limit, usage}, maxTokens: 16, quota: 1000},
			{name: "no output asked for", chunks: []string{usage}, quota: 1000},
		} {
			t.Run(client.path+"/"+tc.name, func(t *testing.T) {
				fixture := newResponsesWSBillingTest(t, `tier("input", p * 2)`, func(*websocket.Conn, *http.Request) {}, tc.chunks...)
				request, err := http.NewRequest(http.MethodPost, fixture.gatewayURL+client.path,
					strings.NewReader(fmt.Sprintf(`{"model":"ws-billing","max_tokens":%d,"stream":true,"messages":[{"role":"user","content":"hello"}]}`, tc.maxTokens)))
				require.NoError(t, err)
				request.Header.Set("Authorization", "Bearer sk-"+fixture.token.Key)
				request.Header.Set("Content-Type", "application/json")
				response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
				require.NoError(t, err)
				defer response.Body.Close()
				body, err := io.ReadAll(response.Body)
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, response.StatusCode, string(body))
				assert.Contains(t, string(body), client.ending)
				select {
				case <-fixture.httpDone:
				case <-time.After(5 * time.Second):
					t.Fatal("HTTP request did not finish")
				}

				assertResponsesWSAccounting(t, fixture, []int{tc.quota})
				var log model.Log
				require.NoError(t, model.LOG_DB.Where("token_id = ? AND type = ?", fixture.token.Id, model.LogTypeConsume).First(&log).Error)
				var other map[string]any
				require.NoError(t, common.UnmarshalJsonStr(log.Other, &other))
				assert.Equal(t, 1000, log.PromptTokens)
				if tc.quota > 0 {
					assert.NotContains(t, other, "empty_answer")
					return
				}
				assert.Equal(t, true, other["empty_answer"])
				assert.Contains(t, log.Content, emptyAnswerMessage)
			})
		}
	}
}
