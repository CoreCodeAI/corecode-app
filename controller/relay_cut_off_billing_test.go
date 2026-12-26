package controller

import (
	"context"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	cutOffMessage = "The answer broke off before it was finished, so nothing was charged"
	// 1000 input and 10 output tokens at ratio 5, output counted five times.
	opus55AnswerQuota = 5250
)

// An answer the upstream breaks off is a failed request, which costs nothing.
// One the model finished costs its price however the connection ends, and so
// does one the client walked away from.
func TestRelayChargesNothingForAnAnswerThatBrokeOff(t *testing.T) {
	const midway, stopReason, silent, lost, closed = "content_block_delta", "message_delta", "silent", "lost", "closed"
	for _, test := range []struct {
		name       string
		after, how string // the event the upstream sends last, and what it does then
		clientGone bool
		quota      int // -1 for whatever the partial output costs
		endReason  string
	}{
		{name: "connection lost midway", after: midway, how: lost, endReason: "scanner_error"},
		{name: "stream closed midway", after: midway, how: closed, endReason: "eof"},
		{name: "upstream silent until the timeout", after: midway, how: silent, endReason: "timeout"},
		{name: "connection lost after the stop reason", after: stopReason, how: lost, quota: opus55AnswerQuota, endReason: "scanner_error"},
		{name: "stream closed after the stop reason", after: stopReason, how: closed, quota: opus55AnswerQuota, endReason: "eof"},
		{name: "client left midway", after: midway, how: silent, clientGone: true, quota: -1, endReason: "client_gone"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newRefusalRelay(t, 0)
			r.lastEvent, r.ending = test.after, test.how
			constant.StreamingTimeout = 1
			if test.clientGone {
				constant.StreamingTimeout = 30
				ctx, leave := context.WithCancel(context.Background())
				defer leave()
				r.prepare = func(c *gin.Context) {
					c.Request = c.Request.WithContext(ctx)
					c.Writer = &leavingClient{ResponseWriter: c.Writer, leave: leave}
				}
			}
			response, calls := r.send("hello", true)

			assert.Equal(t, []string{"pool:" + opus55}, calls)
			assert.Contains(t, response.Body.String(), "ANSWER", "the customer keeps what arrived")
			require.Positive(t, r.held[0], "the request was reserved for")
			log, other := r.consumeLog()
			stream, ok := other["stream_status"].(map[string]any)
			require.True(t, ok)
			assert.Equal(t, test.endReason, stream["end_reason"])
			assert.Equal(t, 1000, log.PromptTokens, "the log keeps the usage the upstream reported")
			if test.quota < 0 {
				assert.Positive(t, log.Quota)
			} else {
				assert.Equal(t, test.quota, log.Quota)
			}
			r.refundedTo(log.Quota, "the reservation settles to the charge")
			if log.Quota == 0 {
				assert.Contains(t, log.Content, cutOffMessage)
				assert.Equal(t, true, other["cut_off"])
				assert.Equal(t, "error", stream["status"])
			} else {
				assert.NotContains(t, log.Content, cutOffMessage)
				assert.NotContains(t, other, "cut_off")
			}
		})
	}
}

// leavingClient hangs up as soon as it has read the answer's text.
type leavingClient struct {
	gin.ResponseWriter
	leave func()
}

func (w *leavingClient) Write(p []byte) (int, error) {
	return w.WriteString(string(p))
}

func (w *leavingClient) WriteString(s string) (int, error) {
	n, err := w.ResponseWriter.WriteString(s)
	if strings.Contains(s, "ANSWER") {
		w.leave()
	}
	return n, err
}
