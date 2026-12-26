package operation_setting

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/QuantumNous/new-api/setting/config"
)

// RefusalFallbackSetting serves a refused request from a lower model instead of
// returning the refusal, the way Anthropic's own server-side fallback does
// (platform.claude.com/docs/en/build-with-claude/refusals-and-fallback). That
// beta is offered on API-key platforms only, and the subscription pool drops
// the request parameter, so the relay performs the fallback itself: it holds
// the refused attempt back from the client and asks the next model in the
// requested model's chain.
//
// A refusal of these categories says the asked-for model declines the subject,
// not that the customer violates the usage policy, so the violation guard
// records it and restricts no one.
type RefusalFallbackSetting struct {
	Enabled bool `json:"enabled"`
	// Categories lists the upstream refusal categories a fallback answers,
	// separated by commas or whitespace. "none" stands for a refusal the
	// upstream gave no category for, which Anthropic also routes to a
	// fallback model. reasoning_extraction is deliberately absent: Anthropic
	// recommends no fallback model for it.
	Categories string `json:"categories"`
	// Chains lists one requested model per line, followed by the models a
	// refusal of it may be answered by, in order, separated by ">". Only
	// Anthropic's permitted targets belong here; a model with no line is
	// never answered by another.
	Chains string `json:"chains"`
	// CyberCategories lists the categories whose fallback starts at the end of
	// the chain. Anthropic routes a cyber refusal of Opus 5.5 to Opus 4.8,
	// not to Opus 5, because the intermediate model refuses it too.
	CyberCategories string `json:"cyber_categories"`
	// StickySeconds keeps a conversation that was answered by a fallback model
	// on that model, as Anthropic's sticky routing does, so its later turns do
	// not spend a refused attempt each. 0 turns stickiness off.
	StickySeconds int `json:"sticky_seconds"`
}

// RefusalFallbackNoCategory is Categories' name for a refusal whose upstream
// named no category.
const RefusalFallbackNoCategory = "none"

var refusalFallbackSetting = RefusalFallbackSetting{
	// Off until an operator turns it on: it changes which model answers a
	// customer's request.
	Enabled: false,
	// Anthropic retries these on a fallback model. reasoning_extraction and
	// general_harms are left out: it never retries them.
	Categories: "cyber,cryptanalysis,bio,frontier_llm,none",
	// Anthropic's permitted fallback targets, closest model first
	// (.../refusals-and-fallback/reference/fallback-models). Haiku has none.
	Chains: strings.Join([]string{
		"claude-opus-5-6>claude-opus-5-5>claude-opus-5>claude-opus-4-8",
		"claude-opus-5-5>claude-opus-5>claude-opus-4-8",
		"claude-opus-5>claude-opus-4-8",
		"claude-sonnet-5-6>claude-sonnet-5-5>claude-sonnet-5",
		"claude-sonnet-5-5>claude-sonnet-5",
		"claude-fable-5-2>claude-fable-5-1>claude-opus-5>claude-opus-4-8",
		"claude-fable-5-1>claude-opus-5>claude-opus-4-8",
	}, "\n"),
	CyberCategories: "cyber,cryptanalysis",
	StickySeconds:   3600,
}

func init() {
	config.GlobalConfig.Register("refusal_fallback_setting", &refusalFallbackSetting)
}

func GetRefusalFallbackSetting() *RefusalFallbackSetting {
	return &refusalFallbackSetting
}

func refusalFallbackListSeparator(r rune) bool {
	return r == ',' || r == '，' || unicode.IsSpace(r)
}

// FallbackCategory reports whether a refusal of this category is answered by a
// fallback model rather than counted against the customer. An empty category is
// named by RefusalFallbackNoCategory.
func (s RefusalFallbackSetting) FallbackCategory(category string) bool {
	return refusalCategoryListed(s.Categories, category)
}

// refusalCategoryListed reports whether list, separated by commas or
// whitespace, names a refusal category. An empty category is named by
// RefusalFallbackNoCategory.
func refusalCategoryListed(list, category string) bool {
	if category == "" {
		category = RefusalFallbackNoCategory
	}
	for _, listed := range strings.FieldsFunc(list, refusalFallbackListSeparator) {
		if strings.EqualFold(listed, category) {
			return true
		}
	}
	return false
}

// cyberCategory reports whether the fallback of this category starts at the end
// of the chain.
func (s RefusalFallbackSetting) cyberCategory(category string) bool {
	for _, listed := range strings.FieldsFunc(s.CyberCategories, refusalFallbackListSeparator) {
		if strings.EqualFold(listed, category) {
			return true
		}
	}
	return false
}

// MayAnswer reports whether modelName may answer a request that refusedBy
// declined in this category. Enabled does not matter: a client can switch
// models itself, as Claude Code does.
func (s RefusalFallbackSetting) MayAnswer(refusedBy, category, modelName string) bool {
	return s.FallbackCategory(category) &&
		slices.ContainsFunc(s.Chain(refusedBy), func(name string) bool { return strings.EqualFold(name, modelName) })
}

// Chain is the models a refusal of modelName may be answered by, in order, or
// nothing when the model has no chain. It names each model once and never
// modelName itself, so a walk down it always ends.
func (s RefusalFallbackSetting) Chain(modelName string) []string {
	for _, line := range strings.Split(s.Chains, "\n") {
		parts := strings.Split(line, ">")
		if len(parts) < 2 {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(parts[0]), modelName) {
			continue
		}
		chain := make([]string, 0, len(parts)-1)
		for _, part := range parts[1:] {
			trimmed := strings.TrimSpace(part)
			repeated := slices.ContainsFunc(chain, func(earlier string) bool { return strings.EqualFold(earlier, trimmed) })
			if trimmed != "" && !repeated && !strings.EqualFold(trimmed, modelName) {
				chain = append(chain, trimmed)
			}
		}
		return chain
	}
	return nil
}

// NextModel is the model that answers a refusal of requested, served so far by
// servedBy, for category. servedBy is the requested model itself on the first
// refusal. It returns "" when the chain is spent, when the model has no chain,
// or when the category is not answered by a fallback.
//
// A cyber refusal goes to the end of the chain from wherever it happens: the
// models between refuse it too, and each one would spend another refusal on a
// pool account.
func (s RefusalFallbackSetting) NextModel(requested, servedBy, category string) string {
	if !s.FallbackCategory(category) {
		return ""
	}
	chain := s.Chain(requested)
	if len(chain) == 0 {
		return ""
	}
	if s.cyberCategory(category) {
		if last := chain[len(chain)-1]; !strings.EqualFold(last, servedBy) {
			return last
		}
		return ""
	}
	if strings.EqualFold(requested, servedBy) {
		return chain[0]
	}
	for i, candidate := range chain {
		if strings.EqualFold(candidate, servedBy) && i+1 < len(chain) {
			return chain[i+1]
		}
	}
	return ""
}

// ValidateRefusalFallbackOption checks one refusal_fallback_setting field value
// before it is saved.
func ValidateRefusalFallbackOption(field string, value string) error {
	switch field {
	case "sticky_seconds":
		if number, err := strconv.Atoi(value); err != nil || number < 0 {
			return fmt.Errorf("Refusal fallback %s must be a non-negative whole number", field)
		}
	case "chains":
		for _, line := range strings.Split(value, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parts := strings.Split(line, ">")
			if len(parts) < 2 {
				return fmt.Errorf("Refusal fallback chain %q must read model>fallback", line)
			}
			seen := make(map[string]bool, len(parts))
			for _, part := range parts {
				name := strings.ToLower(strings.TrimSpace(part))
				if name == "" {
					return fmt.Errorf("Refusal fallback chain %q must read model>fallback", line)
				}
				if seen[name] {
					return fmt.Errorf("Refusal fallback chain %q names %s twice", line, name)
				}
				seen[name] = true
			}
		}
	}
	return nil
}
