package controller

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

const (
	firstByteLimit = 200 * time.Millisecond
	slowFirstByte  = 1200 * time.Millisecond
)

// newStalledPoolRelay answers from the pool only after slowFirstByte, under a
// policy that waits firstByteLimit.
func newStalledPoolRelay(t *testing.T, retryTimes int) *refusalRelay {
	r := newRefusalRelay(t, retryTimes)
	r.delay["pool:"+opus55] = slowFirstByte
	r.prepare = func(c *gin.Context) { service.RequestPolicy(c).StreamFirstByteTimeout = firstByteLimit }
	return r
}

func TestRelayLeavesAStreamingChannelThatSendsNothing(t *testing.T) {
	r := newStalledPoolRelay(t, 3)

	started := time.Now()
	response, calls := r.send("hello", true)

	assert.Less(t, time.Since(started), slowFirstByte, "the answer does not wait for the stalled channel")
	assert.Equal(t, []string{"pool:" + opus55, "backup:" + opus55}, calls)
	assert.Contains(t, response.Body.String(), "ANSWER")
	assert.NotContains(t, response.Body.String(), "event: error")
	log, _ := r.consumeLog()
	assert.Equal(t, r.channels["backup"].Id, log.ChannelId)
	assert.Equal(t, log.Quota, r.spent(), "only the answer is charged")
}

// A slow answer beats none: the limit applies only while another channel can
// take the request over.
func TestRelayWaitsForASlowChannelNothingCanReplace(t *testing.T) {
	for name, test := range map[string]struct {
		retryTimes int
		stream     bool
		prepare    func(r *refusalRelay)
	}{
		"no other channel": {retryTimes: 3, stream: true, prepare: func(r *refusalRelay) {
			r.channels["backup"].Status = common.ChannelStatusManuallyDisabled
			r.reload()
		}},
		"no retry left": {retryTimes: 0, stream: true},
		"attempt limit reached": {retryTimes: 3, stream: true, prepare: func(r *refusalRelay) {
			limit := r.prepare
			r.prepare = func(c *gin.Context) {
				limit(c)
				service.RequestPolicy(c).RelayMaxAttempts = 1
			}
		}},
		"not streaming": {retryTimes: 3},
	} {
		t.Run(name, func(t *testing.T) {
			r := newStalledPoolRelay(t, test.retryTimes)
			if test.prepare != nil {
				test.prepare(r)
			}

			response, calls := r.send("hello", test.stream)

			assert.Equal(t, []string{"pool:" + opus55}, calls)
			assert.Contains(t, response.Body.String(), "ANSWER")
		})
	}
}

// Once every channel was tried, the last one is waited for.
func TestRelayWaitsForTheLastUntriedChannel(t *testing.T) {
	r := newStalledPoolRelay(t, 3)
	r.delay["backup:"+opus55] = 2 * firstByteLimit

	response, calls := r.send("hello", true)

	assert.Equal(t, []string{"pool:" + opus55, "backup:" + opus55}, calls)
	assert.Contains(t, response.Body.String(), "ANSWER")
}

// An exclusive channel's conversation never returns once it moves, so a slow
// answer does not move it.
func TestRelayWaitsForTheExclusiveChannelThatOwnsTheConversation(t *testing.T) {
	r := newStalledPoolRelay(t, 3)
	r.makePoolExclusive()
	r.stream = true
	pool, session := "pool:"+opus55, uuid.NewString()
	delete(r.delay, pool)
	_, calls := r.turn(911, session, openingTurn)
	assert.Equal(t, []string{pool}, calls)

	r.delay[pool] = slowFirstByte
	response, calls := r.turn(911, session, laterTurn)

	assert.Equal(t, []string{pool}, calls)
	assert.Contains(t, response.Body.String(), "ANSWER")
}

// Leaving a slow channel is a routing decision, not a reason to disable it.
func TestRelayKeepsTheChannelItLeft(t *testing.T) {
	previous := common.AutomaticDisableChannelEnabled
	common.AutomaticDisableChannelEnabled = true
	t.Cleanup(func() { common.AutomaticDisableChannelEnabled = previous })
	r := newStalledPoolRelay(t, 3)

	r.send("hello", true)

	var pool model.Channel
	assert.NoError(t, r.db.First(&pool, r.channels["pool"].Id).Error)
	assert.Equal(t, common.ChannelStatusEnabled, pool.Status)
}
