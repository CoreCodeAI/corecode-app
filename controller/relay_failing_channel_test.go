package controller

import (
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	poolCall   = "pool:" + opus55
	backupCall = "backup:" + opus55
)

// newFailingPoolRelay fails every request to the pool with status, under a
// policy that steps around failing channels.
func newFailingPoolRelay(t *testing.T, status int) *refusalRelay {
	r := newRefusalRelay(t, 3)
	letSessionsSwitch(t)
	r.fail[poolCall] = status
	r.prepare = func(c *gin.Context) { service.RequestPolicy(c).AvoidFailingChannels = true }
	forget := func() { service.ForgetFailingChannel(r.channels["pool"].Id) }
	forget()
	t.Cleanup(forget)
	return r
}

// newSessions sends the first turn of count sessions, each on its own token, and
// returns the upstream calls of the last one.
func (r *refusalRelay) newSessions(firstToken, count int) (calls []string) {
	for i := range count {
		_, calls = r.turn(firstToken+i, uuid.NewString(), openingTurn)
	}
	return calls
}

func TestRelayStepsAroundAFailingChannel(t *testing.T) {
	r := newFailingPoolRelay(t, http.StatusServiceUnavailable)
	session := uuid.NewString()
	delete(r.fail, poolCall)
	_, calls := r.turn(920, session, openingTurn)
	require.Equal(t, []string{poolCall}, calls)
	// The pool's one answer leaves five failures a clear majority.
	r.fail[poolCall] = http.StatusServiceUnavailable

	assert.Equal(t, []string{poolCall, backupCall}, r.newSessions(921, 5), "the pool is still asked first")
	assert.Equal(t, []string{backupCall}, r.newSessions(930, 1))
	for range 2 {
		response, calls := r.turn(920, session, laterTurn)
		assert.Equal(t, []string{backupCall}, calls, "a session leaves the failing channel it was on")
		assert.Contains(t, response.Body.String(), "ANSWER")
	}
	log, other := r.consumeLog()
	assert.Equal(t, r.channels["backup"].Id, log.ChannelId)
	encoded, err := common.Marshal(other)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"reason":"channel_failing"`, "the log says why the pool was skipped")

	delete(r.fail, poolCall)
	service.ForgetFailingChannel(r.channels["pool"].Id)
	assert.Equal(t, []string{poolCall}, r.newSessions(931, 1), "a channel an operator changed is tried at once")
}

func TestRelayStillAsksAFailingChannel(t *testing.T) {
	for name, test := range map[string]struct {
		status  int
		prepare func(r *refusalRelay)
		want    []string
	}{
		"while the option is off": {status: http.StatusServiceUnavailable, want: []string{poolCall, backupCall}, prepare: func(r *refusalRelay) {
			r.prepare = nil
		}},
		"when no other channel serves the model": {status: http.StatusServiceUnavailable, want: []string{poolCall, poolCall, poolCall, poolCall}, prepare: func(r *refusalRelay) {
			r.channels["backup"].Status = common.ChannelStatusManuallyDisabled
			r.reload()
		}},
		// The upstream turned down what the customer sent.
		"after 400s": {status: http.StatusBadRequest, want: []string{poolCall}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newFailingPoolRelay(t, test.status)
			if test.prepare != nil {
				test.prepare(r)
			}
			assert.Equal(t, test.want, r.newSessions(940, 7))
		})
	}
}

// A conversation that leaves its exclusive channel never returns, so only the
// channel's failure of that conversation moves it.
func TestRelayAsksTheFailingExclusiveChannelThatOwnsTheConversation(t *testing.T) {
	r := newFailingPoolRelay(t, http.StatusServiceUnavailable)
	r.makePoolExclusive()
	session := uuid.NewString()
	delete(r.fail, poolCall)
	_, calls := r.turn(950, session, openingTurn)
	require.Equal(t, []string{poolCall}, calls)
	r.fail[poolCall] = http.StatusServiceUnavailable
	r.newSessions(951, 5)
	require.Equal(t, []string{backupCall}, r.newSessions(960, 1))

	_, calls = r.turn(950, session, laterTurn)

	assert.Equal(t, []string{poolCall, backupCall}, calls)
}

// Stepping around a channel is a routing decision, not a reason to disable it.
func TestRelayKeepsTheFailingChannelEnabled(t *testing.T) {
	previous := common.AutomaticDisableChannelEnabled
	common.AutomaticDisableChannelEnabled = true
	t.Cleanup(func() { common.AutomaticDisableChannelEnabled = previous })
	r := newFailingPoolRelay(t, http.StatusServiceUnavailable)

	require.Equal(t, []string{backupCall}, r.newSessions(970, 6))

	var pool model.Channel
	require.NoError(t, r.db.First(&pool, r.channels["pool"].Id).Error)
	assert.Equal(t, common.ChannelStatusEnabled, pool.Status)
}
