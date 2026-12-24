package controller

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An upstream that fails after the first keepalive ping has sent the client
// nothing but comments, so the request still moves to the next channel.
func TestRelayRetriesAnotherChannelAfterOnlyKeepAlivePings(t *testing.T) {
	r := newRefusalRelay(t, 3)
	general := operation_setting.GetGeneralSetting()
	general.PingIntervalEnabled, general.PingIntervalSeconds = true, 1
	r.fail["pool:"+opus55] = http.StatusBadGateway
	r.delay[opus55] = 1500 * time.Millisecond

	response, calls := r.send("hello", true)
	body := response.Body.String()

	assert.Equal(t, []string{"pool:" + opus55, "backup:" + opus55}, calls)
	require.Contains(t, body, ": PING")
	assert.Less(t, strings.Index(body, ": PING"), strings.Index(body, "message_start"))
	assert.Equal(t, 1, strings.Count(body, "event: message_start"), "one answer reaches the client")
	assert.Contains(t, body, "ANSWER")
	assert.NotContains(t, body, "event: error")
	log, _ := r.consumeLog()
	assert.Equal(t, r.channels["backup"].Id, log.ChannelId)
	assert.Equal(t, log.Quota, r.spent(), "only the answer is charged")
}

// When every channel fails, the client gets one error on the open stream and
// pays nothing.
func TestRelayReportsOneErrorWhenEveryChannelFailsAfterPings(t *testing.T) {
	r := newRefusalRelay(t, 1)
	general := operation_setting.GetGeneralSetting()
	general.PingIntervalEnabled, general.PingIntervalSeconds = true, 1
	r.fail["pool:"+opus55], r.fail["backup:"+opus55] = http.StatusBadGateway, http.StatusBadGateway
	r.delay[opus55] = 1200 * time.Millisecond

	response, calls := r.send("hello", true)
	body := response.Body.String()

	assert.Equal(t, []string{"pool:" + opus55, "backup:" + opus55}, calls)
	require.Contains(t, body, ": PING")
	assert.Equal(t, 1, strings.Count(body, "event: error"))
	// The refund runs in the background after the answer.
	assert.Eventually(t, func() bool { return r.spent() == 0 }, 5*time.Second, 5*time.Millisecond, "the reserved quota is returned")
}
