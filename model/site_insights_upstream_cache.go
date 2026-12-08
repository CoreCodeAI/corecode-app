package model

import (
	"cmp"
	"slices"
)

// CoreCode fork: input-weighted cache rates by billing group and channel,
// replayed from the logs. A log's input is its uncached prompt, read by the
// rule billing recorded on the log itself (uncachedPrompt), plus its cache
// reads and writes, so a channel mixing Anthropic-style and OpenAI-style
// usage is counted right log by log.

// insightCacheUse is one group's served requests on one channel in an hour.
type insightCacheUse struct {
	Requests   int64 `json:"requests"`
	Input      int64 `json:"input"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
}

func (c *insightCacheUse) merge(other insightCacheUse) {
	c.Requests += other.Requests
	c.Input += other.Input
	c.CacheRead += other.CacheRead
	c.CacheWrite += other.CacheWrite
}

// logInputTokens is a served log's input: its uncached prompt plus its cache
// reads and writes.
func logInputTokens(log insightLog, other logOtherFields) int64 {
	return uncachedPrompt(log, other) + other.CacheTokens + other.CacheCreationTokens
}

func (g *insightGroupUse) addCache(channelID int, log insightLog, other logOtherFields) {
	if g.Cache == nil {
		g.Cache = map[int]*insightCacheUse{}
	}
	use := g.Cache[channelID]
	if use == nil {
		use = &insightCacheUse{}
		g.Cache[channelID] = use
	}
	use.merge(insightCacheUse{Requests: 1, Input: logInputTokens(log, other),
		CacheRead: other.CacheTokens, CacheWrite: other.CacheCreationTokens})
}

// UpstreamCacheChannel is one group's served requests on one channel over
// the range. CacheRate is CacheRead over Input, 0 without input.
type UpstreamCacheChannel struct {
	ChannelID  int     `json:"channel_id"`
	Requests   int64   `json:"requests"`
	Input      int64   `json:"input_tokens"`
	CacheRead  int64   `json:"cache_read_tokens"`
	CacheWrite int64   `json:"cache_write_tokens"`
	CacheRate  float64 `json:"cache_rate"`
}

// UpstreamCacheGroup is one billing group's figures, its channels busiest
// first by input.
type UpstreamCacheGroup struct {
	Group      string                 `json:"group"`
	Requests   int64                  `json:"requests"`
	Input      int64                  `json:"input_tokens"`
	CacheRead  int64                  `json:"cache_read_tokens"`
	CacheWrite int64                  `json:"cache_write_tokens"`
	CacheRate  float64                `json:"cache_rate"`
	Channels   []UpstreamCacheChannel `json:"channels"`
}

// upstreamCacheGroups sums the groups' cache use over the hours stored at the
// current version; a stale hour has no cache figures and is left out rather
// than read as no cache. Groups come busiest first by input.
func upstreamCacheGroups(hours []*insightHour) []UpstreamCacheGroup {
	sums := map[string]map[int]*insightCacheUse{}
	for _, hour := range hours {
		if hour.stale {
			continue
		}
		for name, group := range hour.summary.Groups {
			for channel, use := range group.Cache {
				if sums[name] == nil {
					sums[name] = map[int]*insightCacheUse{}
				}
				sum := sums[name][channel]
				if sum == nil {
					sum = &insightCacheUse{}
					sums[name][channel] = sum
				}
				sum.merge(*use)
			}
		}
	}
	result := make([]UpstreamCacheGroup, 0, len(sums))
	for name, channels := range sums {
		group := UpstreamCacheGroup{Group: name, Channels: make([]UpstreamCacheChannel, 0, len(channels))}
		for id, use := range channels {
			group.Requests += use.Requests
			group.Input += use.Input
			group.CacheRead += use.CacheRead
			group.CacheWrite += use.CacheWrite
			group.Channels = append(group.Channels, UpstreamCacheChannel{ChannelID: id, Requests: use.Requests,
				Input: use.Input, CacheRead: use.CacheRead, CacheWrite: use.CacheWrite,
				CacheRate: ratio(float64(use.CacheRead), float64(use.Input))})
		}
		group.CacheRate = ratio(float64(group.CacheRead), float64(group.Input))
		slices.SortFunc(group.Channels, func(a, b UpstreamCacheChannel) int {
			return cmp.Or(cmp.Compare(b.Input, a.Input), cmp.Compare(a.ChannelID, b.ChannelID))
		})
		result = append(result, group)
	}
	slices.SortFunc(result, func(a, b UpstreamCacheGroup) int {
		return cmp.Or(cmp.Compare(b.Input, a.Input), cmp.Compare(a.Group, b.Group))
	})
	return result
}
