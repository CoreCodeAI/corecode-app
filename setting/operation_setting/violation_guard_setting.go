package operation_setting

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/QuantumNous/new-api/setting/config"
)

const (
	// ViolationGuardModeObserve records upstream refusals and what the policy
	// would have done, without restricting anyone.
	ViolationGuardModeObserve = "observe"
	// ViolationGuardModeEnforce suspends, bans and blocks as the policy says.
	ViolationGuardModeEnforce = "enforce"
)

// ViolationGuardSetting turns an upstream usage-policy refusal into a strike
// against the customer who sent the request. The strikes before SuspendStrikes
// only block their conversations; the one that reaches it suspends the
// customer's relay access for SuspendHours. BanStrikes strikes within
// StrikeWindowDays disable the account. A refused conversation stays blocked
// for the strike window, except as LenientCategories says.
type ViolationGuardSetting struct {
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode"`
	// SuspendHours is how long a suspending strike suspends relay access.
	// Refusals inside this period belong to the same strike; after a strike
	// that suspends no one, or when this is 0, only those within ten minutes
	// do.
	SuspendHours int `json:"suspend_hours"`
	// SuspendStrikes is the strike within the window that suspends relay
	// access; an earlier strike only blocks its conversation. 0 and 1 both
	// suspend at the first strike.
	SuspendStrikes int `json:"suspend_strikes"`
	// BanStrikes disables the account when its strikes within the window
	// reach this number; 0 never disables. Reaching it by a lenient category
	// only suspends: the operators are told and decide on the ban.
	BanStrikes       int `json:"ban_strikes"`
	StrikeWindowDays int `json:"strike_window_days"`
	// LenientCategories lists upstream refusal categories, separated by commas
	// or whitespace, whose refusals are first only warnings that restrict
	// nothing; see LenientWarnings. A refusal of these categories only holds
	// its conversation; the conversation is blocked when it is refused again
	// within ten minutes.
	LenientCategories string `json:"lenient_categories"`
	// LenientWarnings is how many incidents of one lenient category a customer
	// is only warned about within LenientWarningWindowSeconds; the next
	// incident of that category is a strike. 0 strikes the first.
	LenientWarnings int `json:"lenient_warnings"`
	// ClientCheckLimit stops forwarding a customer's client checks once the
	// upstream has refused this many of them within ClientCheckWindowSeconds;
	// 0 always forwards them. See clientCheckRefusal in the service package.
	ClientCheckLimit int `json:"client_check_limit"`
	// UncountedModels lists model name prefixes, separated by commas or
	// whitespace, whose refusals of a lenient category neither warn nor
	// strike: the upstream's classifier for these models refuses ordinary
	// requests for the client's own system prompt and tools. Such a refusal
	// is recorded as model_refusal and holds its conversation; see
	// ModelRefusalLimit.
	UncountedModels string `json:"uncounted_models"`
	// ModelRefusalLimit stops forwarding a customer's requests to the
	// uncounted models once the upstream has refused this many of them within
	// ModelRefusalWindowSeconds; 0 always forwards them.
	ModelRefusalLimit int `json:"model_refusal_limit"`
	// TrustAfterLifts is how often an operator must have lifted a customer's
	// violations before a lenient refusal of theirs stays a warning instead of
	// counting as a strike. Repeated lifts are the operators' own verdict that
	// the upstream classifier misreads this customer's work. 0 turns it off; a
	// category that is not lenient still counts, whatever this is.
	TrustAfterLifts int `json:"trust_after_lifts"`
	// FeishuWebhook is the custom bot told about each suspension, each ban
	// and each customer who reached BanStrikes by a lenient category; empty
	// sends nothing. FeishuSecret signs the message when the bot asks for a
	// signature.
	FeishuWebhook string `json:"feishu_webhook"`
	FeishuSecret  string `json:"feishu_secret"`
}

// ClientCheckWindowSeconds is how long a refused client check counts toward
// ClientCheckLimit.
const ClientCheckWindowSeconds = 24 * 3600

// ModelRefusalWindowSeconds is how long a model_refusal counts toward
// ModelRefusalLimit.
const ModelRefusalWindowSeconds = 24 * 3600

// LenientWarningWindowSeconds is how long a lenient incident counts toward
// LenientWarnings.
const LenientWarningWindowSeconds = 24 * 3600

// LenientCategory reports whether a refusal of this category is warned about
// before it counts as a strike.
//
// An empty category is a refusal whose upstream did not say why: some
// Anthropic-compatible relays drop stop_details from the response. The guard
// cannot tell it from a lenient category, which most categorized refusals
// are, so it is lenient whenever any category is. Treating it as strict
// suspended customers for their client's own checks and let three of them
// disable an account.
func (s ViolationGuardSetting) LenientCategory(category string) bool {
	lenientCategories := strings.FieldsFunc(s.LenientCategories, violationGuardListSeparator)
	if category == "" {
		return len(lenientCategories) > 0
	}
	for _, lenient := range lenientCategories {
		if strings.EqualFold(lenient, category) {
			return true
		}
	}
	return false
}

// SuspendStrikeLimit is SuspendStrikes, with 0 read as 1.
func (s ViolationGuardSetting) SuspendStrikeLimit() int {
	return max(s.SuspendStrikes, 1)
}

// UncountedModel reports whether the model's name starts with one of
// UncountedModels.
func (s ViolationGuardSetting) UncountedModel(modelName string) bool {
	if modelName == "" {
		return false
	}
	modelName = strings.ToLower(modelName)
	for _, prefix := range strings.FieldsFunc(s.UncountedModels, violationGuardListSeparator) {
		if strings.HasPrefix(modelName, strings.ToLower(prefix)) {
			return true
		}
	}
	return false
}

func violationGuardListSeparator(r rune) bool {
	return r == ',' || r == '，' || unicode.IsSpace(r)
}

var violationGuardSetting = ViolationGuardSetting{
	Mode:         ViolationGuardModeObserve,
	SuspendHours: 24,
	// One refused conversation is blocked; the customer keeps the rest of
	// their sessions. A second strike within the window suspends.
	SuspendStrikes:   2,
	BanStrikes:       2,
	StrikeWindowDays: 30,
	// Anthropic's classifier refuses many ordinary agent sessions with this
	// category, so its refusals warn before they count.
	LenientCategories: "reasoning_extraction",
	// Two incidents of a category in a day are warnings; a customer who keeps
	// being refused is struck at the third.
	LenientWarnings: 2,
	// A client that keeps sending checks the upstream refuses costs the pool
	// account a refusal each time, and the customer gains nothing from them.
	ClientCheckLimit: 5,
	// Fable's classifier refuses agent clients' context about seven times as
	// often as Opus's, so its refusals rarely say what the customer asked.
	UncountedModels: "claude-fable",
	// Three refusals in a day show the client's context keeps being refused;
	// the customer can use another model meanwhile.
	ModelRefusalLimit: 3,
	// Two lifts of the same customer say the operators do not believe the
	// classifier about them.
	TrustAfterLifts: 2,
}

func init() {
	config.GlobalConfig.Register("violation_guard_setting", &violationGuardSetting)
}

func GetViolationGuardSetting() *ViolationGuardSetting {
	return &violationGuardSetting
}

// ValidateViolationGuardOption checks one violation_guard_setting field value
// before it is saved.
func ValidateViolationGuardOption(field string, value string) error {
	switch field {
	case "mode":
		if value != ViolationGuardModeObserve && value != ViolationGuardModeEnforce {
			return fmt.Errorf("Violation guard mode must be observe or enforce")
		}
	case "suspend_hours", "suspend_strikes", "ban_strikes", "client_check_limit", "lenient_warnings", "model_refusal_limit", "trust_after_lifts":
		if number, err := strconv.Atoi(value); err != nil || number < 0 {
			return fmt.Errorf("Violation guard %s must be a non-negative whole number", field)
		}
	case "strike_window_days":
		if number, err := strconv.Atoi(value); err != nil || number < 1 {
			return fmt.Errorf("Violation guard strike window must be at least 1 day")
		}
	}
	return nil
}
