package controller

import (
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/stretchr/testify/assert"
)

const (
	unbilledRefusalMessage = "The model declined this request before any output, so nothing was charged"
	// 1000 input tokens at ratio 5, then the same with 10 output tokens counted
	// five times.
	refusedInputQuota   = 5000
	refusedPartwayQuota = 5250
)

// Anthropic bills a refusal before any output only in some categories, and one
// partway through in every category. The customer pays by the same rule.
func TestRelayChargesARefusalTheWayAnthropicBillsIt(t *testing.T) {
	for _, test := range []struct {
		category string
		partway  bool
		quota    int
	}{
		{category: "cyber"},
		{category: "cryptanalysis"},
		{category: "general_harms"},
		{category: ""},
		{category: "bio", quota: refusedInputQuota},
		{category: "frontier_llm", quota: refusedInputQuota},
		{category: "reasoning_extraction", quota: refusedInputQuota},
		{category: "a_category_added_later", quota: refusedInputQuota},
		{category: "cyber", partway: true, quota: refusedPartwayQuota},
	} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("category=%s/partway=%t/stream=%t", test.category, test.partway, stream), func(t *testing.T) {
				r := newRefusalRelay(t, 0)
				operation_setting.GetRefusalFallbackSetting().Enabled = false
				r.refuse[opus55], r.partway = test.category, test.partway
				response, calls := r.send("a request it declines", stream)

				assert.Equal(t, []string{"pool:" + opus55}, calls)
				assert.Contains(t, response.Body.String(), `"stop_reason":"refusal"`, "the customer receives the refusal")
				r.refundedTo(test.quota, "the reservation settles to the charge")
				log, other := r.consumeLog()
				assert.Equal(t, test.quota, log.Quota)
				assert.Equal(t, 1000, log.PromptTokens, "the log keeps the usage the upstream reported")
				assert.Equal(t, true, other["upstream_refusal"])
				if test.quota == 0 {
					assert.Contains(t, log.Content, unbilledRefusalMessage)
				} else {
					assert.NotContains(t, log.Content, unbilledRefusalMessage)
				}
			})
		}
	}
}

func TestRelayChargesEveryRefusalWhenNoCategoryIsUnbilled(t *testing.T) {
	setting := operation_setting.GetRefusalBillingSetting()
	previous := *setting
	t.Cleanup(func() { *setting = previous })
	setting.UnbilledCategories = ""

	r := newRefusalRelay(t, 0)
	r.refuse[opus55] = "general_harms"
	r.send("a request it declines", true)
	r.refundedTo(refusedInputQuota, "the input is charged")
}
