package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/stretchr/testify/assert"
)

func TestClaudeCodeOnlyGroupsFollowTheClientSettingNotTheDescription(t *testing.T) {
	ccSetting := operation_setting.GetClaudeCodeClientSetting()
	originalGroups := ccSetting.Groups
	ccSetting.Groups = []string{"cc-pool", "cc-channel", "hidden"}
	t.Cleanup(func() { ccSetting.Groups = originalGroups })

	usable := map[string]string{
		"cc-pool":    "Pool",
		"cc-channel": "Channel",
		"gemini":     "Recommended in Claude Code",
		"auto":       "",
	}

	// Sorted, only usable groups, and a description naming Claude Code does not count.
	assert.Equal(t, []string{"cc-channel", "cc-pool"}, claudeCodeOnlyGroups(usable))
	assert.Equal(t, []string{}, claudeCodeOnlyGroups(map[string]string{}))
}
