package model

import (
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// installTieredSelectionCache points the channel cache at a fixed candidate
// list. The list must be ordered by priority descending, as InitChannelCache
// leaves it.
func installTieredSelectionCache(t *testing.T, channels []*Channel) {
	t.Helper()
	previousMemory := common.MemoryCacheEnabled
	previousChannels := channelsIDM
	previousGroups := group2model2channels
	common.MemoryCacheEnabled = true
	channelsIDM = make(map[int]*Channel, len(channels))
	ids := make([]int, 0, len(channels))
	for _, channel := range channels {
		channelsIDM[channel.Id] = channel
		ids = append(ids, channel.Id)
	}
	group2model2channels = map[string]map[string][]int{"group": {"model": ids}}
	t.Cleanup(func() {
		common.MemoryCacheEnabled = previousMemory
		channelsIDM = previousChannels
		group2model2channels = previousGroups
	})
}

func unusedFilter(channelIDs ...int) []dto.ChannelFilter {
	return []dto.ChannelFilter{{
		Kind:               dto.FilterPreferUnusedChannel,
		ExcludedChannelIDs: channelIDs,
	}}
}

func TestSelectionWalksEveryChannelInAPriorityTierBeforeFallingBack(t *testing.T) {
	installTieredSelectionCache(t, []*Channel{
		{Id: 1, Priority: common.GetPointer[int64](10), Weight: common.GetPointer[uint](0)},
		{Id: 2, Priority: common.GetPointer[int64](10), Weight: common.GetPointer[uint](0)},
		{Id: 3, Priority: common.GetPointer[int64](0), Weight: common.GetPointer[uint](0)},
	})

	first, err := GetRandomSatisfiedChannel("group", "model", 0, nil)
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Contains(t, []int{1, 2}, first.Id)

	second, err := GetRandomSatisfiedChannel("group", "model", 1, unusedFilter(first.Id))
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Contains(t, []int{1, 2}, second.Id)
	assert.NotEqual(t, first.Id, second.Id, "the second attempt stays in the tier and picks its other channel")

	third, err := GetRandomSatisfiedChannel("group", "model", 2, unusedFilter(first.Id, second.Id))
	require.NoError(t, err)
	require.NotNil(t, third)
	assert.Equal(t, 3, third.Id, "the third attempt falls to the next priority tier")
}

func TestSelectionFallsBackToAUsedChannelWhenItsTierHasNoOther(t *testing.T) {
	installTieredSelectionCache(t, []*Channel{
		{Id: 7, Priority: common.GetPointer[int64](10), Weight: common.GetPointer[uint](0)},
		{Id: 8, Priority: common.GetPointer[int64](0), Weight: common.GetPointer[uint](0)},
	})

	selected, err := GetRandomSatisfiedChannel("group", "model", 0, unusedFilter(7))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, 7, selected.Id, "a single-channel tier retries its channel instead of skipping it")
}

func TestSelectionPastTheLastTierStaysInTheLowestTier(t *testing.T) {
	installTieredSelectionCache(t, []*Channel{
		{Id: 1, Priority: common.GetPointer[int64](10), Weight: common.GetPointer[uint](0)},
		{Id: 2, Priority: common.GetPointer[int64](0), Weight: common.GetPointer[uint](0)},
		{Id: 3, Priority: common.GetPointer[int64](0), Weight: common.GetPointer[uint](0)},
	})

	selected, err := GetRandomSatisfiedChannel("group", "model", 99, unusedFilter(1, 2))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, 3, selected.Id)
}

func TestDatabaseSelectionWalksEachChannelInAPriorityTier(t *testing.T) {
	useScheduledChannelDatabase(t)
	common.MemoryCacheEnabled = false
	autoBan := 0
	const modelName = "tier-model"
	insert := func(priority int64) *Channel {
		channel := Channel{
			Type:     1,
			Name:     fmt.Sprintf("tier-%d", priority),
			Key:      "key",
			Status:   common.ChannelStatusEnabled,
			Models:   modelName,
			Group:    "default",
			Priority: common.GetPointer[int64](priority),
			AutoBan:  &autoBan,
		}
		require.NoError(t, channel.Insert())
		return &channel
	}
	topA := insert(10)
	topB := insert(10)
	low := insert(0)

	first, err := GetChannel("default", modelName, 0, nil)
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Contains(t, []int{topA.Id, topB.Id}, first.Id)

	second, err := GetChannel("default", modelName, 1, unusedFilter(first.Id))
	require.NoError(t, err)
	require.NotNil(t, second)
	assert.Contains(t, []int{topA.Id, topB.Id}, second.Id)
	assert.NotEqual(t, first.Id, second.Id)

	third, err := GetChannel("default", modelName, 2, unusedFilter(first.Id, second.Id))
	require.NoError(t, err)
	require.NotNil(t, third)
	assert.Equal(t, low.Id, third.Id)
}

func TestSelectionKeepsWeightRandomWithinTheTargetTier(t *testing.T) {
	installTieredSelectionCache(t, []*Channel{
		{Id: 1, Priority: common.GetPointer[int64](10), Weight: common.GetPointer[uint](100)},
		{Id: 2, Priority: common.GetPointer[int64](10), Weight: common.GetPointer[uint](1)},
		{Id: 3, Priority: common.GetPointer[int64](0), Weight: common.GetPointer[uint](100)},
	})

	counts := map[int]int{}
	for i := 0; i < 500; i++ {
		selected, err := GetRandomSatisfiedChannel("group", "model", 0, nil)
		require.NoError(t, err)
		require.NotNil(t, selected)
		counts[selected.Id]++
	}
	require.Zero(t, counts[3], "a lower tier must not receive first-attempt traffic")
	assert.Greater(t, counts[1], counts[2], "the higher weight wins more draws within one tier")
}
