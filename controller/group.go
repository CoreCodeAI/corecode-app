package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

func GetGroups(c *gin.Context) {
	groupNames := make([]string, 0)
	for groupName := range ratio_setting.GetGroupRatioCopy() {
		groupNames = append(groupNames, groupName)
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    groupNames,
	})
}

func GetUserGroups(c *gin.Context) {
	usableGroups := make(map[string]map[string]any)
	userGroup := ""
	// /api/user/groups is public, so anonymous requests have no user id and use the public groups
	userId := c.GetInt("id")
	if userId > 0 {
		userGroup, _ = model.GetUserGroup(userId, false)
	}
	// CoreCode: the ratios include the user level's discount, as billing does.
	levelRatio, _ := model.UserLevelRatio(userId)
	userUsableGroups := service.GetUserOfferedGroups(userGroup)
	for groupName, _ := range ratio_setting.GetGroupRatioCopy() {
		// UserUsableGroups contains the groups that the user can use
		if desc, ok := userUsableGroups[groupName]; ok {
			usableGroups[groupName] = map[string]any{
				"ratio": service.GetUserGroupRatio(userGroup, groupName) * levelRatio,
				"desc":  desc,
				// CoreCode fork: the console offers only Claude Code setup for these.
				"claude_code_only": operation_setting.IsClaudeCodeOnlyGroup(groupName),
				"codex_only":       operation_setting.IsCodexOnlyGroup(groupName),
			}
		}
	}
	if _, ok := userUsableGroups["auto"]; ok {
		usableGroups["auto"] = map[string]any{
			"ratio":            "auto",
			"desc":             setting.GetUsableGroupDescription("auto"),
			"claude_code_only": false,
			"codex_only":       false,
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    usableGroups,
	})
}
