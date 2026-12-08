package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The cache rate is replayed log by log: each log's input is read by the
// rule billing recorded on it, so one channel serving Anthropic-style and
// OpenAI-style usage is counted right, where summing prompt tokens and
// guessing the rule per channel is not.
func TestUpstreamCacheGroupsReplayEachLog(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useInsightsTestDB(t, dialect)
			require.NoError(t, DB.AutoMigrate(&Option{}, &Channel{}))
			t.Cleanup(func() { require.NoError(t, DB.Migrator().DropTable(&Option{}, &Channel{})) })

			const hour1 = int64(1759248000)
			const hour2 = hour1 + 3600
			relay := "https://usdj.example.cc"
			require.NoError(t, DB.Create(&[]Channel{
				{Id: 3, Name: "claude", Type: 14, Key: "k3", Status: common.ChannelStatusEnabled, BaseURL: &relay},
				{Id: 7, Name: "relay", Type: 1, Key: "k7", Status: common.ChannelStatusEnabled, BaseURL: &relay},
			}).Error)
			alice := registerAffiliateTestUser(t, "alice", "")
			root := &User{Username: "root", DisplayName: "root", Role: common.RoleRootUser, Status: common.UserStatusEnabled}
			require.NoError(t, root.Insert(0))

			consume := func(user *User, at int64, channel int, group, model string, prompt int, other string) Log {
				return Log{UserId: user.Id, Username: user.Username, Type: LogTypeConsume, CreatedAt: at, ChannelId: channel,
					Group: group, ModelName: model, Quota: 1000, PromptTokens: prompt, UseTime: 1, Other: other}
			}
			require.NoError(t, LOG_DB.Create(&[]Log{
				// Anthropic usage: prompt leaves the cache out. Input 100+800+100.
				consume(alice, hour1+10, 3, "claude", "[REDACTED]", 100,
					`{"claude":true,"cache_tokens":800,"cache_creation_tokens":100}`),
				// Claude sold through an OpenAI-style relay: prompt includes the
				// cache, as billing recorded. Input 1000.
				consume(alice, hour1+20, 7, "claude", "[REDACTED]", 1000,
					`{"prompt_includes_cache":true,"cache_tokens":500}`),
				// A GPT log on the same relay whose billing recorded the prompt
				// without the cache. Input 200+200.
				consume(alice, hour1+30, 7, "gpt", "gpt-6.2", 200,
					`{"prompt_includes_cache":false,"cache_tokens":200}`),
				// Staff: on the channel, in no group's figures.
				consume(root, hour1+40, 3, "claude", "[REDACTED]", 1000, `{"claude":true}`),
			}).Error)

			// An hour stored at the previous version has no cache figures and
			// is left out rather than read as no cache.
			require.NoError(t, DB.Create(&InsightHour{HourStart: hour2, Version: insightHourVersion - 1, CreatedAt: hour2 + 7200,
				Data: `{"requests":5,"groups":{"claude":{"requests":5,"quota":0,"cache":{"3":{"requests":5,"input":1000}}}}}`}).Error)
			require.NoError(t, DB.Create(&InsightChannelHour{HourStart: hour2, ChannelId: 3, ModelName: "[REDACTED]",
				Requests: 5, PromptTokens: 1000, CacheRead: 999}).Error)

			insights, err := GetUpstreamInsights(InsightsRange{Start: hour1, End: hour1 + 86400, Offset: 8 * 3600})
			require.NoError(t, err)
			assert.Equal(t, 1, insights.StaleHours)

			assert.Equal(t, []UpstreamCacheGroup{
				{Group: "claude", Requests: 2, Input: 2000, CacheRead: 1300, CacheWrite: 100, CacheRate: 0.65, Channels: []UpstreamCacheChannel{
					{ChannelID: 3, Requests: 1, Input: 1000, CacheRead: 800, CacheWrite: 100, CacheRate: 0.8},
					{ChannelID: 7, Requests: 1, Input: 1000, CacheRead: 500, CacheRate: 0.5},
				}},
				{Group: "gpt", Requests: 1, Input: 400, CacheRead: 200, CacheRate: 0.5, Channels: []UpstreamCacheChannel{
					{ChannelID: 7, Requests: 1, Input: 400, CacheRead: 200, CacheRate: 0.5},
				}},
			}, insights.CacheGroups)

			byID := map[int]UpstreamChannel{}
			for _, channel := range insights.Channels {
				byID[channel.ID] = channel
			}
			// Summed prompt tokens read the relay as 700/1200 under the
			// OpenAI rule; replayed, it is 700/1400.
			assert.EqualValues(t, 1200, byID[7].PromptTokens)
			assert.EqualValues(t, 1400, byID[7].CacheInput)
			assert.EqualValues(t, 700, byID[7].CacheHit)
			// Staff's input counts on the channel; the stale hour's cache
			// reads stay in the summed figure and out of the replayed one.
			assert.EqualValues(t, 2000, byID[3].CacheInput)
			assert.EqualValues(t, 800, byID[3].CacheHit)
			assert.EqualValues(t, 1799, byID[3].CacheRead)
		})
	}
}
