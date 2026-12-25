package service

import (
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"

	"github.com/gin-gonic/gin"
)

// A channel is failing a model once, within failingWindow, at least
// failingMinFailures attempts failed and they were at least four in five of
// the attempts that finished. Requests then try the group's other channels
// first for failingFirstWait. After the wait one attempt tests the channel:
// an answer ends it, a failure doubles the wait up to failingMaxWait.
const (
	failingWindow      = time.Minute
	failingMinFailures = 5
	failingFirstWait   = time.Minute
	failingMaxWait     = 5 * time.Minute
)

type channelModel struct {
	channelID int
	model     string
}

// channelHealth counts the attempts of the current window. While wait is set
// the channel is failing and the counts are not used.
type channelHealth struct {
	windowStart time.Time
	failures    int
	answers     int
	wait        time.Duration
	since       time.Time
	until       time.Time
}

// channelHealthBook is process memory: two servers running during a release
// each learn a failing channel from their own attempts. Its size is bounded by
// the channels and the models they list, since only selected channels enter it.
type channelHealthBook struct {
	mu      sync.Mutex
	entries map[channelModel]*channelHealth
}

var channelHealths = &channelHealthBook{entries: map[channelModel]*channelHealth{}}

// ChannelAttempt is one attempt on a channel whose outcome counts towards
// whether the channel is failing. The zero value counts nothing.
type ChannelAttempt struct {
	key     channelModel
	started time.Time
	test    bool
}

// BeginChannelAttempt starts an attempt on the channel for the model the
// request was routed by. The first attempt after a failing channel's wait is
// its test, and holds other requests off for another wait.
func BeginChannelAttempt(c *gin.Context, channelID int, modelName string) ChannelAttempt {
	// A request on the caller's own upstream key says nothing about the channel's.
	if !RequestPolicy(c).AvoidFailingChannels || common.GetContextKeyBool(c, constant.ContextKeyChannelUpstreamKeyUsed) {
		return ChannelAttempt{}
	}
	return channelHealths.begin(channelModel{channelID, modelName}, time.Now())
}

// Finish records how the attempt ended.
func (a ChannelAttempt) Finish(c *gin.Context, err *types.NewAPIError) {
	if a.started.IsZero() {
		return
	}
	answered := err == nil || err.GetErrorCode() == types.ErrorCodeUpstreamRefusalFallback
	if !answered && (c.Request.Context().Err() != nil || !channelAtFault(err)) {
		return
	}
	switch wait, recovered := channelHealths.finish(a, answered, time.Now()); {
	case wait > 0:
		common.SysLog(common.LogText("channel #%d is failing %s: other channels go first for %s", a.key.channelID, a.key.model, wait))
	case recovered:
		common.SysLog(common.LogText("channel #%d answers %s again", a.key.channelID, a.key.model))
	}
}

// channelAtFault reports a failure that another request on the channel would
// likely meet too. Any other 4xx answers what the request asked for, and a
// local or non-retryable error never tested the channel.
func channelAtFault(err *types.NewAPIError) bool {
	if types.IsChannelError(err) {
		return true
	}
	if types.IsSkipRetryError(err) || RelayErrorSource(err) == "local" {
		return false
	}
	switch err.StatusCode {
	case http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusTooManyRequests:
		return true
	}
	return err.StatusCode >= http.StatusInternalServerError
}

func (b *channelHealthBook) begin(key channelModel, now time.Time) ChannelAttempt {
	b.mu.Lock()
	defer b.mu.Unlock()
	attempt := ChannelAttempt{key: key, started: now}
	if health := b.entries[key]; health != nil && health.wait > 0 && !now.Before(health.until) {
		attempt.test = true
		health.until = now.Add(health.wait)
	}
	return attempt
}

// finish returns the wait that the outcome started, and whether it ended one.
func (b *channelHealthBook) finish(attempt ChannelAttempt, answered bool, now time.Time) (wait time.Duration, recovered bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	health := b.entries[attempt.key]
	if health == nil {
		health = &channelHealth{windowStart: now}
		b.entries[attempt.key] = health
	}
	if health.wait > 0 {
		// A long answer that began before the channel failed is no sign of recovery.
		if attempt.started.Before(health.since) {
			return 0, false
		}
		if answered {
			*health = channelHealth{windowStart: now, answers: 1}
			return 0, true
		}
		if !attempt.test {
			return 0, false
		}
		health.wait = min(2*health.wait, failingMaxWait)
		health.since, health.until = now, now.Add(health.wait)
		return health.wait, false
	}
	if now.Sub(health.windowStart) >= failingWindow {
		*health = channelHealth{windowStart: now}
	}
	if answered {
		health.answers++
	} else {
		health.failures++
	}
	if health.failures < failingMinFailures || health.failures < 4*health.answers {
		return 0, false
	}
	*health = channelHealth{wait: failingFirstWait, since: now, until: now.Add(failingFirstWait)}
	return health.wait, false
}

// ForgetFailingChannel lets a channel take requests again at once. An operator
// who just changed it does not wait for the next test.
func ForgetFailingChannel(channelID int) {
	channelHealths.mu.Lock()
	defer channelHealths.mu.Unlock()
	maps.DeleteFunc(channelHealths.entries, func(key channelModel, _ *channelHealth) bool { return key.channelID == channelID })
}

// failing lists the channels to try last for the model.
func (b *channelHealthBook) failing(modelName string, now time.Time) []int {
	b.mu.Lock()
	defer b.mu.Unlock()
	var ids []int
	for key, health := range b.entries {
		if key.model == modelName && health.wait > 0 && now.Before(health.until) {
			ids = append(ids, key.channelID)
		}
	}
	slices.Sort(ids)
	return ids
}

// stepAroundFailing extends filters to exclude the group's channels that are
// failing the model, and lists them. While they are all that is left, filters
// come back unchanged: a failing channel still beats none.
func stepAroundFailing(c *gin.Context, group, modelName string, filters []dto.ChannelFilter) ([]dto.ChannelFilter, []int) {
	if !RequestPolicy(c).AvoidFailingChannels {
		return filters, nil
	}
	failing := slices.DeleteFunc(channelHealths.failing(modelName, time.Now()), func(id int) bool {
		return !model.IsChannelEnabledForGroupModel(group, modelName, id)
	})
	if len(failing) == 0 {
		return filters, nil
	}
	others := slices.Clone(filters)
	for _, id := range failing {
		others = append(others, dto.ChannelFilter{Kind: dto.FilterExcludedChannel, ExcludedChannelID: id})
	}
	if channel, err := model.GetRandomSatisfiedChannel(group, modelName, 0, others); err != nil || channel == nil {
		return filters, nil
	}
	return others, failing
}

// recordFailingSkips notes in the request's decision log why a selection
// passed these channels over.
func recordFailingSkips(c *gin.Context, group string, channelIDs []int) {
	for _, channelID := range channelIDs {
		RequestPolicy(c).AddEvent(PolicyEvent{ChannelID: channelID, Group: group, Decision: PolicyDecision{Action: "skip", Reason: "channel_failing", Source: "routing"}})
	}
}
