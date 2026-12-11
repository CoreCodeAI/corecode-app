package model

import (
	"cmp"
	"slices"
)

// CoreCode fork: the cache view. It serves the upstream view's cache figures
// on their own, so the console can open a tab that reads nothing else: each
// billing group's input-weighted cache rate, with its channels below it.

// ChannelCacheChannel names a channel that served requests in the range.
type ChannelCacheChannel struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Type int    `json:"type"`
}

// ChannelCacheInsights is the cache view: the groups' replayed cache use and
// the names of the channels it mentions. StaleHours counts the hours stored
// under an older rollup version, whose cache figures are left out.
type ChannelCacheInsights struct {
	CacheGroups []UpstreamCacheGroup  `json:"cache_groups"`
	Channels    []ChannelCacheChannel `json:"channels"`
	StaleHours  int                   `json:"stale_hours"`
}

func GetChannelCacheInsights(r InsightsRange) (*ChannelCacheInsights, error) {
	hours, err := loadInsightHours(r)
	if err != nil {
		return nil, err
	}
	stale := 0
	for _, hour := range hours {
		if hour.stale {
			stale++
		}
	}
	groups := upstreamCacheGroups(hours)
	ids := make([]int, 0)
	seen := make(map[int]bool)
	for _, group := range groups {
		for _, channel := range group.Channels {
			if !seen[channel.ChannelID] {
				seen[channel.ChannelID] = true
				ids = append(ids, channel.ChannelID)
			}
		}
	}
	channels := make([]ChannelCacheChannel, 0, len(ids))
	if len(ids) > 0 {
		var rows []struct {
			Id   int
			Name string
			Type int
		}
		if err := DB.Model(&Channel{}).Select("id, name, type").Where("id IN ?", ids).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			channels = append(channels, ChannelCacheChannel{ID: row.Id, Name: row.Name, Type: row.Type})
		}
		slices.SortFunc(channels, func(a, b ChannelCacheChannel) int {
			return cmp.Compare(a.ID, b.ID)
		})
	}
	return &ChannelCacheInsights{CacheGroups: groups, Channels: channels, StaleHours: stale}, nil
}
