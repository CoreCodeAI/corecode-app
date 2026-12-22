package model

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateOptionValueRejectsInvalidMaxTokenAutoGroups(t *testing.T) {
	for _, value := range []string{"", "0", "-1", "1.5", "invalid"} {
		t.Run(value, func(t *testing.T) {
			assert.Error(t, validateOptionValue("MaxTokenAutoGroups", value))
		})
	}
	require.NoError(t, validateOptionValue("MaxTokenAutoGroups", "999999"))
}

func TestValidateOptionValueRejectsSystemTaskRetentionBelowOneDay(t *testing.T) {
	for _, value := range []string{"", "0", "-1", "1.5", "invalid"} {
		t.Run(value, func(t *testing.T) {
			assert.Error(t, validateOptionValue("system_task_setting.retention_days", value))
		})
	}
	require.NoError(t, validateOptionValue("system_task_setting.retention_days", "1"))
	require.NoError(t, validateOptionValue("system_task_setting.retention_days", "30"))
}

// A saved site option reaches the variable the page renderer and /api/status
// read, and a malformed one is refused before it is saved. The upstream cost
// switch defaults on, as corecode.live runs it, and a saved "false" stops it.
func TestSiteOptionsAreValidatedAndApplied(t *testing.T) {
	assert.True(t, operation_setting.UpstreamCostSyncEnabled)

	assert.Error(t, validateOptionValue("SiteTheme", "dark"))
	require.NoError(t, validateOptionValue("SiteTheme", "iskra"))

	previousMap := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() {
		system_setting.SiteTheme = ""
		common.OptionMap = previousMap
	})
	require.NoError(t, updateOptionMap("SiteTheme", "iskra"))
	assert.Equal(t, "iskra", system_setting.SiteTheme)

	t.Cleanup(func() { operation_setting.UpstreamCostSyncEnabled = true })
	require.NoError(t, updateOptionMap("UpstreamCostSyncEnabled", "false"))
	assert.False(t, operation_setting.UpstreamCostSyncEnabled)
}
