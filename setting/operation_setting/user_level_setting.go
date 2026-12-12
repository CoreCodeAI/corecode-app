package operation_setting

import (
	"fmt"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

// CoreCode: user levels. A customer reaches a level by what they have paid in
// total through payment gateways and recorded offline payments, in the
// payment currency (yuan), and every request they make is billed at the
// level's ratio on top of the group ratio. Levels never lapse on their own;
// only a payment marked refunded lowers the total.

// maxUserLevels bounds the ladder so the wallet can show every step.
const maxUserLevels = 20

// UserLevel is one step of the ladder: paid at least MinPaid, requests bill
// at Ratio times the group ratio. Ratio is in (0, 1]; 0.99 is 1% off.
type UserLevel struct {
	Name    string  `json:"name"`
	MinPaid float64 `json:"min_paid"`
	Ratio   float64 `json:"ratio"`
}

// UserLevelSetting holds the ladder. An empty ladder bills every user at the
// group ratio alone, so the levels go live only when an operator writes them.
type UserLevelSetting struct {
	Levels []UserLevel `json:"levels"`
}

var userLevelSetting = UserLevelSetting{Levels: []UserLevel{}}

func init() {
	config.GlobalConfig.Register("user_level_setting", &userLevelSetting)
}

// GetUserLevelSetting returns the live ladder setting.
func GetUserLevelSetting() *UserLevelSetting {
	return &userLevelSetting
}

// UserLevelsEnabled reports whether any level is configured, so callers can
// skip reading the paid total when there is nothing to apply.
func UserLevelsEnabled() bool {
	return len(userLevelSetting.Levels) > 0
}

// UserLevelFor returns the highest level paid reaches. A stored ladder that
// would bill above the group ratio is ignored rather than applied.
func UserLevelFor(paid float64) (UserLevel, bool) {
	var reached UserLevel
	found := false
	for _, level := range userLevelSetting.Levels {
		if !validUserLevelRatio(level.Ratio) || level.MinPaid <= 0 {
			continue
		}
		if paid >= level.MinPaid && (!found || level.MinPaid > reached.MinPaid) {
			reached, found = level, true
		}
	}
	return reached, found
}

func validUserLevelRatio(ratio float64) bool {
	return ratio > 0 && ratio <= 1
}

// ValidateUserLevels checks a ladder before it is saved: named steps with a
// positive, distinct amount and a ratio in (0, 1], where a higher step never
// costs more than a lower one.
func ValidateUserLevels(value string) error {
	var levels []UserLevel
	if err := common.UnmarshalJsonStr(value, &levels); err != nil {
		return fmt.Errorf("User levels must be a JSON list of {name, min_paid, ratio}: %w", err)
	}
	if len(levels) > maxUserLevels {
		return fmt.Errorf("At most %d user levels can be configured", maxUserLevels)
	}
	names := make(map[string]bool, len(levels))
	amounts := make(map[float64]bool, len(levels))
	for _, level := range levels {
		name := strings.TrimSpace(level.Name)
		if name == "" {
			return fmt.Errorf("Each user level needs a name")
		}
		if names[name] {
			return fmt.Errorf("User level name %s appears twice", name)
		}
		names[name] = true
		if level.MinPaid <= 0 {
			return fmt.Errorf("User level %s needs a positive amount", name)
		}
		if amounts[level.MinPaid] {
			return fmt.Errorf("User level amount %v appears twice", level.MinPaid)
		}
		amounts[level.MinPaid] = true
		if !validUserLevelRatio(level.Ratio) {
			return fmt.Errorf("User level %s needs a ratio above 0 and at most 1", name)
		}
	}
	sorted := append([]UserLevel(nil), levels...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].MinPaid < sorted[j].MinPaid })
	for i := 1; i < len(sorted); i++ {
		if sorted[i].Ratio > sorted[i-1].Ratio {
			return fmt.Errorf("User level %s costs more than the lower level %s", sorted[i].Name, sorted[i-1].Name)
		}
	}
	return nil
}
