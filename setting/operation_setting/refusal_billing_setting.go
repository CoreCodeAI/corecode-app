package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// RefusalBillingSetting says which refusals cost the customer nothing.
//
// Anthropic does not bill a request it refuses before any output, except in
// the categories it lists as billed, and says that list can change
// (platform.claude.com/docs/en/build-with-claude/refusals-and-fallback/pricing).
// The refusal reports its tokens in usage either way, so the category is the
// only way to tell.
type RefusalBillingSetting struct {
	// UnbilledCategories lists the refusal categories that are not charged
	// when the refusal comes before any output, separated by commas or
	// whitespace. "none" stands for a refusal without a category. Empty
	// charges every refusal for its input.
	UnbilledCategories string `json:"unbilled_categories"`
}

var refusalBillingSetting = RefusalBillingSetting{
	// Anthropic bills bio, frontier_llm and reasoning_extraction.
	UnbilledCategories: "cyber,cryptanalysis,general_harms,none",
}

func init() {
	config.GlobalConfig.Register("refusal_billing_setting", &refusalBillingSetting)
}

func GetRefusalBillingSetting() *RefusalBillingSetting {
	return &refusalBillingSetting
}

// Unbilled reports whether a refusal of this category is free when it comes
// before any output.
func (s RefusalBillingSetting) Unbilled(category string) bool {
	return refusalCategoryListed(s.UnbilledCategories, category)
}
