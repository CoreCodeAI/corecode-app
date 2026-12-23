package claude

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

// A refusal that stops the answer before it starts is the one a lower model
// can still serve. Anthropic's own server-side fallback replaces it with that
// model's answer, and the client never sees the refused attempt. The relay
// does the same, so it must not have sent the refused attempt's events yet:
// refusalFallbackGate holds a stream's opening events back until it knows
// whether an answer or a refusal follows.
//
// Only message_start and ping precede the answer, so the hold ends at the
// first content event. It costs the time between those events, and only while
// a refusal of this attempt could be answered by another model.
type refusalFallbackGate struct {
	armed    bool
	released bool
	held     []string
}

func newRefusalFallbackGate(c *gin.Context, info *relaycommon.RelayInfo) *refusalFallbackGate {
	return &refusalFallbackGate{armed: service.RefusalFallbackPossible(c, info)}
}

// feed takes one stream event. It returns the events to process now, in
// order, and a fallback error when the upstream refused before any output and
// another model may answer. An unarmed or released gate passes events straight
// through.
func (g *refusalFallbackGate) feed(c *gin.Context, info *relaycommon.RelayInfo, data string) ([]string, *types.NewAPIError) {
	if g == nil || !g.armed || g.released {
		return []string{data}, nil
	}
	g.held = append(g.held, data)

	var response dto.ClaudeResponse
	if err := common.UnmarshalJsonStr(data, &response); err != nil {
		// An event this gate cannot read is not one it can judge; the handler
		// reports the parse failure.
		return g.release(), nil
	}
	if response.Type == "message_start" || response.Type == "ping" {
		return nil, nil
	}
	// Any other event settles it: this is either the refusal or an answer.
	if err := planRefusalFallback(c, info, &response); err != nil {
		g.held = nil
		return nil, err
	}
	return g.release(), nil
}

// drain is the events still held when the stream ended without an answer or a
// fallback, so the client receives what the upstream sent.
func (g *refusalFallbackGate) drain() []string {
	if g == nil || !g.armed || g.released {
		return nil
	}
	return g.release()
}

func (g *refusalFallbackGate) release() []string {
	g.released = true
	held := g.held
	g.held = nil
	return held
}

// planRefusalFallback returns the fallback error when response, a whole message
// or a message_delta, is a refusal another model answers. The caller has
// written nothing of the attempt yet, so the refusal stays invisible to the
// client.
func planRefusalFallback(c *gin.Context, info *relaycommon.RelayInfo, response *dto.ClaudeResponse) *types.NewAPIError {
	stopReason, details := response.StopReason, response.StopDetails
	if response.Delta != nil && response.Delta.StopReason != nil {
		stopReason, details = *response.Delta.StopReason, response.Delta.StopDetails
	}
	if !isClaudeRefusal(stopReason) {
		return nil
	}
	category := ""
	if details != nil && details.Category != nil {
		category = *details.Category
	}
	if !service.PlanRefusalFallback(c, info, category) {
		return nil
	}
	return types.NewError(errors.New("upstream refused the request; another model answers it"), types.ErrorCodeUpstreamRefusalFallback)
}
