package model

import (
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

func IsChannelEnabledForGroupModel(group string, modelName string, channelID int) bool {
	if group == "" || modelName == "" || channelID <= 0 {
		return false
	}
	if !common.MemoryCacheEnabled {
		return isChannelEnabledForGroupModelDB(group, modelName, channelID)
	}

	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	if group2model2channels == nil {
		return false
	}

	if isChannelIDInList(group2model2channels[group][modelName], channelID) {
		return true
	}
	normalized := ratio_setting.RoutingMatchModelName(modelName)
	if normalized != "" && normalized != modelName {
		return isChannelIDInList(group2model2channels[group][normalized], channelID)
	}
	return false
}

func IsChannelEnabledForAnyGroupModel(groups []string, modelName string, channelID int) bool {
	if len(groups) == 0 {
		return false
	}
	for _, g := range groups {
		if IsChannelEnabledForGroupModel(g, modelName, channelID) {
			return true
		}
	}
	return false
}

func isChannelEnabledForGroupModelDB(group string, modelName string, channelID int) bool {
	var count int64
	err := DB.Model(&Ability{}).
		Where(commonGroupCol+" = ? and model = ? and channel_id = ? and enabled = ?", group, modelName, channelID, true).
		Count(&count).Error
	if err == nil && count > 0 {
		return true
	}
	normalized := ratio_setting.RoutingMatchModelName(modelName)
	if normalized == "" || normalized == modelName {
		return false
	}
	count = 0
	err = DB.Model(&Ability{}).
		Where(commonGroupCol+" = ? and model = ? and channel_id = ? and enabled = ?", group, normalized, channelID, true).
		Count(&count).Error
	return err == nil && count > 0
}

func isChannelIDInList(list []int, channelID int) bool {
	return slices.Contains(list, channelID)
}

// IsChannelInTopPriority reports whether channelID is in the highest priority
// tier among the enabled channels of group and model that pass filters: the
// tier a first attempt selects from. It reads candidates as
// GetRandomSatisfiedChannel does, the exact model name first and the routing
// name when that has none. A channel outside those candidates, or a lookup
// without the memory cache, reports true, leaving the caller's other checks to
// decide.
func IsChannelInTopPriority(group string, modelName string, channelID int, filters []dto.ChannelFilter) bool {
	if !common.MemoryCacheEnabled {
		return true
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	candidates, _ := filterCandidateIDs(group2model2channels[group][modelName], modelName, filters)
	if len(candidates) == 0 {
		normalized := ratio_setting.RoutingMatchModelName(modelName)
		candidates, _ = filterCandidateIDs(group2model2channels[group][normalized], modelName, filters)
	}
	if !slices.Contains(candidates, channelID) {
		return true
	}
	self, ok := channelsIDM[channelID]
	if !ok {
		return true
	}
	priority := self.GetPriority()
	for _, id := range candidates {
		if other, ok := channelsIDM[id]; ok && other.GetPriority() > priority {
			return false
		}
	}
	return true
}
