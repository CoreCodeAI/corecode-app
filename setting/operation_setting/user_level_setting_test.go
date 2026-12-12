package operation_setting

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testUserLadder = `[
	{"name":"V1","min_paid":5000,"ratio":0.99},
	{"name":"V2","min_paid":20000,"ratio":0.98},
	{"name":"V6","min_paid":1000000,"ratio":0.95}
]`

func TestValidateUserLevels(t *testing.T) {
	cases := []struct {
		name  string
		value string
		ok    bool
	}{
		{"agreed ladder", testUserLadder, true},
		{"empty ladder turns levels off", `[]`, true},
		{"not a list", `{"V1":0.99}`, false},
		{"missing name", `[{"name":" ","min_paid":5000,"ratio":0.99}]`, false},
		{"zero amount", `[{"name":"V1","min_paid":0,"ratio":0.99}]`, false},
		{"ratio above 1 would raise prices", `[{"name":"V1","min_paid":5000,"ratio":1.01}]`, false},
		{"zero ratio would bill nothing", `[{"name":"V1","min_paid":5000,"ratio":0}]`, false},
		{"repeated amount", `[{"name":"V1","min_paid":5000,"ratio":0.99},{"name":"V2","min_paid":5000,"ratio":0.98}]`, false},
		{"repeated name", `[{"name":"V1","min_paid":5000,"ratio":0.99},{"name":"V1","min_paid":20000,"ratio":0.98}]`, false},
		{"higher level costs more", `[{"name":"V1","min_paid":5000,"ratio":0.98},{"name":"V2","min_paid":20000,"ratio":0.99}]`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateUserLevels(tc.value)
			if tc.ok {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}

func TestUserLevelForPicksTheHighestReached(t *testing.T) {
	saved := userLevelSetting.Levels
	t.Cleanup(func() { userLevelSetting.Levels = saved })
	userLevelSetting.Levels = []UserLevel{
		{Name: "V6", MinPaid: 1000000, Ratio: 0.95},
		{Name: "V1", MinPaid: 5000, Ratio: 0.99},
		{Name: "V2", MinPaid: 20000, Ratio: 0.98},
	}

	_, ok := UserLevelFor(4999.99)
	assert.False(t, ok)
	for paid, want := range map[float64]string{5000: "V1", 19999: "V1", 20000: "V2", 999999: "V2", 1000000: "V6", 5000000: "V6"} {
		level, ok := UserLevelFor(paid)
		require.True(t, ok, paid)
		assert.Equal(t, want, level.Name, paid)
	}

	// A stored step that would bill above the group ratio is never applied.
	userLevelSetting.Levels = []UserLevel{{Name: "bad", MinPaid: 1, Ratio: 1.5}}
	_, ok = UserLevelFor(100)
	assert.False(t, ok)
}
