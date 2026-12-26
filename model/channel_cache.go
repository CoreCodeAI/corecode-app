package model

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

var group2model2channels map[string]map[string][]int // enabled channel
var channelsIDM map[int]*Channel                     // all channels include disabled
// channel2advancedCustomConfig caches parsed Advanced Custom (type 58) configs so
// path-aware selection avoids re-parsing JSON per request. Refreshed on full sync.
var channel2advancedCustomConfig map[int]*kitdto.AdvancedCustomConfig
var channelSyncLock sync.RWMutex
var exclusiveSessionGroups map[string]bool

// SessionExclusive reads the routing flag without repairing malformed settings
// or writing to a cached channel while the picker holds a read lock.
func (channel *Channel) SessionExclusive() bool {
	if channel == nil || channel.Setting == nil || *channel.Setting == "" {
		return false
	}
	var setting struct {
		SessionExclusive bool `json:"session_exclusive"`
	}
	return common.Unmarshal([]byte(*channel.Setting), &setting) == nil && setting.SessionExclusive
}

// SessionStrict reads the routing flag the way SessionExclusive does.
func (channel *Channel) SessionStrict() bool {
	if channel == nil || channel.Setting == nil || *channel.Setting == "" {
		return false
	}
	var setting struct {
		SessionStrict bool `json:"session_strict"`
	}
	return common.Unmarshal([]byte(*channel.Setting), &setting) == nil && setting.SessionStrict
}

func indexExclusiveGroups(channels map[int]*Channel) map[string]bool {
	groups := make(map[string]bool)
	for _, ch := range channels {
		if ch.SessionExclusive() {
			for _, group := range ch.GetGroups() {
				groups[group] = true
			}
		}
	}
	return groups
}

// Disabled channels still own sessions. Dropping the group on disable would
// allow those conversations to continue on an unrelated upstream.
func GroupHasSessionExclusive(group string) bool {
	if common.MemoryCacheEnabled {
		channelSyncLock.RLock()
		defer channelSyncLock.RUnlock()
		return exclusiveSessionGroups[group]
	}
	if DB == nil {
		return false
	}
	var channels []*Channel
	if err := DB.Select("group", "setting").Where("setting LIKE ?", "%session_exclusive%").Find(&channels).Error; err != nil {
		return true
	}
	return slices.ContainsFunc(channels, func(ch *Channel) bool {
		return ch.SessionExclusive() && slices.Contains(ch.GetGroups(), group)
	})
}

// channelCacheReloadLock runs one channel cache reload at a time, so a reload
// that read the database earlier never publishes over a later one.
var channelCacheReloadLock sync.Mutex

func InitChannelCache() {
	channelCacheReloadLock.Lock()
	defer channelCacheReloadLock.Unlock()
	if !common.MemoryCacheEnabled {
		InvalidatePricingCache()
		rebuildTaskAliasView()
		return
	}
	newChannelId2channel := make(map[int]*Channel)
	newChannel2advancedCustomConfig := make(map[int]*kitdto.AdvancedCustomConfig)
	var channels []*Channel
	DB.Find(&channels)
	for _, channel := range channels {
		newChannelId2channel[channel.Id] = channel
		if channel.Type == constant.ChannelTypeAdvancedCustom {
			if config := channel.GetOtherSettings().AdvancedCustom; config != nil {
				newChannel2advancedCustomConfig[channel.Id] = config
			}
		}
	}
	newExclusiveGroups := indexExclusiveGroups(newChannelId2channel)
	var abilities []*Ability
	DB.Find(&abilities)
	groups := make(map[string]bool)
	for _, ability := range abilities {
		groups[ability.Group] = true
	}
	newGroup2model2channels := make(map[string]map[string][]int)
	for group := range groups {
		newGroup2model2channels[group] = make(map[string][]int)
	}
	for _, channel := range channels {
		if channel.Status != common.ChannelStatusEnabled {
			continue // skip disabled channels
		}
		groups := strings.SplitSeq(channel.Group, ",")
		for group := range groups {
			models := channel.GetModels()
			for _, model := range models {
				if _, ok := newGroup2model2channels[group][model]; !ok {
					newGroup2model2channels[group][model] = make([]int, 0)
				}
				newGroup2model2channels[group][model] = append(newGroup2model2channels[group][model], channel.Id)
			}
		}
	}

	// sort by priority
	for group, model2channels := range newGroup2model2channels {
		for model, channels := range model2channels {
			sort.Slice(channels, func(i, j int) bool {
				return newChannelId2channel[channels[i]].GetPriority() > newChannelId2channel[channels[j]].GetPriority()
			})
			newGroup2model2channels[group][model] = channels
		}
	}

	channelSyncLock.Lock()
	group2model2channels = newGroup2model2channels
	//channelsIDM = newChannelId2channel
	for i, channel := range newChannelId2channel {
		if channel.ChannelInfo.IsMultiKey {
			channel.Keys = channel.GetKeys()
			if channel.ChannelInfo.MultiKeyMode == constant.MultiKeyModePolling {
				if oldChannel, ok := channelsIDM[i]; ok {
					// 存在旧的渠道，如果是多key且轮询，保留轮询索引信息
					if oldChannel.ChannelInfo.IsMultiKey && oldChannel.ChannelInfo.MultiKeyMode == constant.MultiKeyModePolling {
						channel.ChannelInfo.MultiKeyPollingIndex = oldChannel.ChannelInfo.MultiKeyPollingIndex
					}
				}
			}
		}
	}
	channelsIDM = newChannelId2channel
	exclusiveSessionGroups = newExclusiveGroups
	channel2advancedCustomConfig = newChannel2advancedCustomConfig
	channelSyncLock.Unlock()
	// Lock ordering: InvalidatePricingCache acquires updatePricingLock, and
	// GetPricing (holding updatePricingLock) nests channelSyncLock.RLock via
	// loadPricingAdvancedCustomConfigs. channelSyncLock MUST be released before
	// invalidating the pricing cache, otherwise the reversed order deadlocks.
	InvalidatePricingCache()
	rebuildTaskAliasView()
	common.SysLog(common.LogText("channels synced from database"))
}

func SyncChannelCache(frequency int) {
	for {
		time.Sleep(time.Duration(frequency) * time.Second)
		common.SysLog(common.LogText("syncing channels from database"))
		InitChannelCache()
	}
}

func GetRandomSatisfiedChannel(
	group string,
	model string,
	retry int,
	filters []dto.ChannelFilter,
) (*Channel, error) {
	// if memory cache is disabled, get channel directly from database
	if !common.MemoryCacheEnabled {
		return GetChannel(group, model, retry, filters)
	}

	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	// First, try to find channels with the exact model name.
	channels, _ := filterCandidateIDs(group2model2channels[group][model], model, filters)

	// If no channels found, try to find channels with the normalized model name.
	if len(channels) == 0 {
		normalizedModel := ratio_setting.RoutingMatchModelName(model)
		channels, _ = filterCandidateIDs(group2model2channels[group][normalizedModel], model, filters)
	}

	if len(channels) == 0 {
		return nil, nil
	}

	if len(channels) == 1 {
		if channel, ok := channelsIDM[channels[0]]; ok {
			return channel, nil
		}
		return nil, fmt.Errorf("database consistency error: channel #%d does not exist, please contact the administrator", channels[0])
	}

	tiers, err := channelPriorityTiers(channels)
	if err != nil {
		return nil, err
	}
	targetChannelIDs := tierForAttempt(tiers, retry)
	targetChannelIDs = preferUnusedChannelIDs(targetChannelIDs, preferredUnusedChannelIDs(filters))

	var sumWeight = 0
	targetChannels := make([]*Channel, 0, len(targetChannelIDs))
	for _, channelId := range targetChannelIDs {
		channel, ok := channelsIDM[channelId]
		if !ok {
			return nil, fmt.Errorf("database consistency error: channel #%d does not exist, please contact the administrator", channelId)
		}
		sumWeight += channel.GetWeight()
		targetChannels = append(targetChannels, channel)
	}

	if len(targetChannels) == 0 {
		return nil, errors.New(fmt.Sprintf("no channel found, group: %s, model: %s", group, model))
	}

	// smoothing factor and adjustment
	smoothingFactor := 1
	smoothingAdjustment := 0

	if sumWeight == 0 {
		// when all channels have weight 0, set sumWeight to the number of channels and set smoothing adjustment to 100
		// each channel's effective weight = 100
		sumWeight = len(targetChannels) * 100
		smoothingAdjustment = 100
	} else if sumWeight/len(targetChannels) < 10 {
		// when the average weight is less than 10, set smoothing factor to 100
		smoothingFactor = 100
	}

	// Calculate the total weight of all channels up to endIdx
	totalWeight := sumWeight * smoothingFactor

	// Generate a random value in the range [0, totalWeight)
	randomWeight := rand.Intn(totalWeight)

	// Find a channel based on its weight
	for _, channel := range targetChannels {
		randomWeight -= channel.GetWeight()*smoothingFactor + smoothingAdjustment
		if randomWeight < 0 {
			return channel, nil
		}
	}
	// return null if no channel is not found
	return nil, errors.New("channel not found")
}

// channelPriorityTiers groups candidate ids by priority tier, highest first.
// InitChannelCache sorts each candidate list by priority descending, so a
// single pass preserves the tier order.
func channelPriorityTiers(channels []int) ([][]int, error) {
	tiers := make([][]int, 0, 1)
	var currentPriority int64
	haveTier := false
	for _, channelId := range channels {
		channel, ok := channelsIDM[channelId]
		if !ok {
			return nil, fmt.Errorf("database consistency error: channel #%d does not exist, please contact the administrator", channelId)
		}
		priority := channel.GetPriority()
		if !haveTier || priority != currentPriority {
			tiers = append(tiers, nil)
			currentPriority = priority
			haveTier = true
		}
		tiers[len(tiers)-1] = append(tiers[len(tiers)-1], channelId)
	}
	return tiers, nil
}

// tierForAttempt maps an attempt index to a priority tier. Every channel of a
// tier is attempted once before the next tier is used; an attempt past the
// last tier stays in the lowest tier.
func tierForAttempt[T any](tiers [][]T, retry int) []T {
	if retry < 0 {
		retry = 0
	}
	for _, tier := range tiers {
		if retry < len(tier) {
			return tier
		}
		retry -= len(tier)
	}
	return tiers[len(tiers)-1]
}

// preferredUnusedChannelIDs collects the channels this request already
// attempted.
func preferredUnusedChannelIDs(filters []dto.ChannelFilter) map[int]struct{} {
	var used map[int]struct{}
	for _, filter := range filters {
		if filter.Kind != dto.FilterPreferUnusedChannel {
			continue
		}
		if used == nil {
			used = make(map[int]struct{}, len(filter.ExcludedChannelIDs))
		}
		for _, channelId := range filter.ExcludedChannelIDs {
			used[channelId] = struct{}{}
		}
	}
	return used
}

// preferUnusedChannelIDs keeps the candidates this request has not tried. A
// tier with no unused channel keeps all of its channels so a retry can still
// reuse the only channel that serves it.
func preferUnusedChannelIDs(ids []int, used map[int]struct{}) []int {
	if len(used) == 0 {
		return ids
	}
	fresh := make([]int, 0, len(ids))
	for _, id := range ids {
		if _, ok := used[id]; !ok {
			fresh = append(fresh, id)
		}
	}
	if len(fresh) == 0 {
		return ids
	}
	return fresh
}

// IsModelListed reports whether any channel, enabled or disabled, lists the
// model under its exact or routing-normalized name. It tells a model this
// deployment does not serve from one whose channels are all down.
func IsModelListed(modelName string) bool {
	names := []string{modelName}
	if normalized := ratio_setting.RoutingMatchModelName(modelName); normalized != modelName {
		names = append(names, normalized)
	}
	if !common.MemoryCacheEnabled {
		var count int64
		DB.Model(&Ability{}).Where("model IN ?", names).Count(&count)
		return count > 0
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()
	for _, channel := range channelsIDM {
		for _, listed := range channel.GetModels() {
			if slices.Contains(names, listed) {
				return true
			}
		}
	}
	return false
}

func CacheGetChannel(id int) (*Channel, error) {
	if !common.MemoryCacheEnabled {
		return GetChannelById(id, true)
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	c, ok := channelsIDM[id]
	if !ok {
		return nil, fmt.Errorf("channel #%d no longer exists", id)
	}
	return c, nil
}

func CacheGetChannelInfo(id int) (*ChannelInfo, error) {
	if !common.MemoryCacheEnabled {
		channel, err := GetChannelById(id, true)
		if err != nil {
			return nil, err
		}
		return &channel.ChannelInfo, nil
	}
	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	c, ok := channelsIDM[id]
	if !ok {
		return nil, fmt.Errorf("channel #%d no longer exists", id)
	}
	return &c.ChannelInfo, nil
}

func CacheUpdateChannelStatus(id int, status int) {
	if !common.MemoryCacheEnabled {
		return
	}
	channelSyncLock.Lock()
	defer channelSyncLock.Unlock()
	if channel, ok := channelsIDM[id]; ok {
		channel.Status = status
	}
	if status != common.ChannelStatusEnabled {
		// delete the channel from group2model2channels
		for group, model2channels := range group2model2channels {
			for model, channels := range model2channels {
				for i, channelId := range channels {
					if channelId == id {
						// remove the channel from the slice
						group2model2channels[group][model] = append(channels[:i], channels[i+1:]...)
						break
					}
				}
			}
		}
	}
}

func CacheUpdateChannel(channel *Channel) {
	if !common.MemoryCacheEnabled {
		return
	}
	channelSyncLock.Lock()
	if channel == nil {
		channelSyncLock.Unlock()
		return
	}

	if channelsIDM == nil {
		channelsIDM = make(map[int]*Channel)
	}
	if oldChannel, ok := channelsIDM[channel.Id]; ok {
		logger.LogDebug(nil, "CacheUpdateChannel before: id=%d, name=%s, status=%d, polling_index=%d", channel.Id, channel.Name, channel.Status, oldChannel.ChannelInfo.MultiKeyPollingIndex)
	}
	channelsIDM[channel.Id] = channel
	exclusiveSessionGroups = indexExclusiveGroups(channelsIDM)
	if channel2advancedCustomConfig == nil {
		channel2advancedCustomConfig = make(map[int]*kitdto.AdvancedCustomConfig)
	}
	delete(channel2advancedCustomConfig, channel.Id)
	if channel.Type == constant.ChannelTypeAdvancedCustom {
		if config := channel.GetOtherSettings().AdvancedCustom; config != nil {
			channel2advancedCustomConfig[channel.Id] = config
		}
	}
	logger.LogDebug(nil, "CacheUpdateChannel after: id=%d, name=%s, status=%d, polling_index=%d", channel.Id, channel.Name, channel.Status, channel.ChannelInfo.MultiKeyPollingIndex)
	// Lock ordering: do NOT hold channelSyncLock while calling
	// InvalidatePricingCache. GetPricing acquires updatePricingLock first and then
	// channelSyncLock.RLock (via loadPricingAdvancedCustomConfigs); acquiring
	// updatePricingLock while holding channelSyncLock would be an AB-BA deadlock.
	channelSyncLock.Unlock()
	InvalidatePricingCache()
}
