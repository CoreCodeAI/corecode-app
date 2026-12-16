package service

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A task submission's failure carries an upstream's wording when the upstream
// answered with an error body, and that wording can name the upstream's own
// group. The customer sees the message, so the group stays inside the gateway.
func TestTaskErrorWrapperHidesTheUpstreamGroupName(t *testing.T) {
	upstream := errors.New("No available channel for model seedance-2 under group Claude 真0注入开透传-可蒸馏-特殊 (distributor)")

	taskErr := TaskErrorWrapper(upstream, "fail_to_fetch_task", http.StatusServiceUnavailable)
	assert.Equal(t, "No available channel for model seedance-2 (distributor)", taskErr.Message)

	local := TaskErrorWrapperLocal(errors.New("No available channel for model seedance-2 under group 视频 (retry)"), "get_channel_failed", http.StatusServiceUnavailable)
	assert.Equal(t, "No available channel for model seedance-2 under group 视频 (retry)", local.Message,
		"a message this gateway worded names the customer's own group")
	assert.True(t, local.LocalError)
}
