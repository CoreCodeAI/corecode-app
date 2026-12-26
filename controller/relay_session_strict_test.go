package controller

import (
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// toolLoop is a tool-use turn in progress: the last user message carries only a
// tool result, and the assistant's signed thinking has to be replayed.
const toolLoop = `{"role":"user","content":"hi"},{"role":"assistant","content":[{"type":"thinking","thinking":"x","signature":"sig"},{"type":"tool_use","id":"toolu_1","name":"Read","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"ok"}]}`

func (r *refusalRelay) makeStrict(name string) {
	r.channels[name].Setting = common.GetPointer(`{"session_strict":true}`)
	r.reload()
}

// The strict channel is the lower-priority one, so only the hold can explain a
// request that returns to it.
func TestRelayHoldsAToolLoopOnItsStrictChannel(t *testing.T) {
	r := newRefusalRelay(t, 3)
	letSessionsSwitch(t)
	r.makeStrict("backup")
	session, pool, backup := uuid.NewString(), "pool:"+opus55, "backup:"+opus55

	r.fail[pool] = http.StatusBadGateway
	_, calls := r.turn(911, session, openingTurn)
	assert.Equal(t, []string{pool, backup}, calls)
	delete(r.fail, pool)

	_, calls = r.turn(911, session, toolLoop)
	assert.Equal(t, []string{backup}, calls, "a recovered higher priority does not take the loop")

	r.fail[backup] = http.StatusBadGateway
	for range 2 {
		response, calls := r.turn(911, session, toolLoop)
		assert.Equal(t, []string{backup}, calls, "the failure reaches the client, whose retry returns here")
		assert.Equal(t, http.StatusBadGateway, response.Code)
	}

	response, calls := r.turn(911, session, laterTurn)
	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, pool, calls[len(calls)-1], "a new prompt may leave the failing channel")
}

func TestRelayMovesAToolLoopOffAnOrdinaryChannel(t *testing.T) {
	r := newRefusalRelay(t, 3)
	letSessionsSwitch(t)
	session, pool, backup := uuid.NewString(), "pool:"+opus55, "backup:"+opus55
	_, calls := r.turn(912, session, openingTurn)
	assert.Equal(t, []string{pool}, calls)
	r.fail[pool] = http.StatusBadGateway
	response, calls := r.turn(912, session, toolLoop)
	assert.Equal(t, []string{pool, backup}, calls)
	assert.Equal(t, http.StatusOK, response.Code)
}

func TestRelayStrictChannelHoldsOnlyWhatAnotherWouldRefuse(t *testing.T) {
	r := newRefusalRelay(t, 3)
	letSessionsSwitch(t)
	r.makeStrict("pool")
	session, pool, backup := uuid.NewString(), "pool:"+opus55, "backup:"+opus55
	_, calls := r.turn(913, session, openingTurn)
	assert.Equal(t, []string{pool}, calls)

	r.fail[pool] = http.StatusBadGateway
	_, calls = r.turn(913, session, openingTurn)
	assert.Equal(t, []string{pool}, calls, "a side request must not move the session's pin under its tool loop")
	_, calls = r.turn(913, uuid.NewString(), openingTurn)
	assert.Equal(t, []string{pool, backup}, calls, "a new session on the token's last channel may fail over")

	delete(r.fail, pool)
	_, calls = r.turn(914, uuid.NewString(), openingTurn)
	assert.Equal(t, []string{pool}, calls)
	r.fail[pool] = http.StatusBadGateway
	_, calls = r.turn(914, uuid.NewString(), toolLoop)
	assert.Equal(t, []string{pool}, calls, "without a pin, the token's last channel wrote the loop")
}
