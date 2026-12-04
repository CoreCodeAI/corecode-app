package controller

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpstreamHasNoChannel(t *testing.T) {
	noChannel := types.WithOpenAIError(types.OpenAIError{Message: "No available channel for model m under group g (distributor)", Type: "new_api_error", Code: "model_not_found"}, http.StatusServiceUnavailable)
	assert.True(t, service.UpstreamHasNoChannel(noChannel))
	for name, err := range map[string]*types.NewAPIError{
		"another 503":          types.NewOpenAIError(errors.New("overloaded"), types.ErrorCodeBadResponseStatusCode, http.StatusServiceUnavailable),
		"an unknown model 404": types.WithOpenAIError(types.OpenAIError{Message: "The model does not exist", Code: "model_not_found"}, http.StatusNotFound),
		"no error":             nil,
	} {
		assert.False(t, service.UpstreamHasNoChannel(err), name)
	}
}

func TestExcludedChannelIsLeftOutOfRetries(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	previousGroups := setting.UserUsableGroups2JSONString()
	t.Cleanup(func() { require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousGroups)) })
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1}`))
	const modelName = "excluded-channel-test"
	for _, spec := range []struct {
		id       int
		priority int64
	}{{41, 10}, {42, 5}} {
		channel := model.Channel{
			Id: spec.id, Name: fmt.Sprintf("channel-%d", spec.id), Type: constant.ChannelTypeOpenAI,
			Key: "test-only", Status: common.ChannelStatusEnabled, Models: modelName, Group: "default",
			Priority: common.GetPointer(spec.priority), Weight: common.GetPointer(uint(1)),
		}
		require.NoError(t, db.Create(&channel).Error)
		require.NoError(t, channel.AddAbilities(db))
	}
	for _, cached := range []bool{false, true} {
		common.MemoryCacheEnabled = cached
		model.InitChannelCache()
		t.Run(fmt.Sprintf("cache=%t", cached), func(t *testing.T) {
			ctx := newPinRetryContext()
			exclude := func(id int) {
				service.GetChannelConstraints(ctx).AddFilter(dto.ChannelFilter{Kind: dto.FilterExcludedChannel, ExcludedChannelID: id})
			}
			retry := &service.RetryParam{Ctx: ctx, TokenGroup: "default", ModelName: modelName, Retry: common.GetPointer(0)}

			exclude(41)
			channel, _, err := service.CacheGetRandomSatisfiedChannel(retry)
			require.NoError(t, err)
			require.NotNil(t, channel)
			assert.Equal(t, 42, channel.Id, "the retry goes to the channel that was not excluded")

			exclude(42)
			channel, _, err = service.CacheGetRandomSatisfiedChannel(retry)
			require.NoError(t, err)
			assert.Nil(t, channel, "no channel is left once both are excluded")
		})
	}
}

func TestRetriesTryEveryChannelBeforeRepeatingOne(t *testing.T) {
	db := modelManagementDB(t, "sqlite", "")
	previousGroups := setting.UserUsableGroups2JSONString()
	t.Cleanup(func() { require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(previousGroups)) })
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","solo":"Solo"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"solo":1}`))
	const modelName = "untried-channel-test"
	for _, spec := range []struct {
		id       int
		priority int64
		group    string
	}{{51, 5, "default"}, {52, 5, "default"}, {53, 3, "default"}, {54, 5, "solo"}} {
		channel := model.Channel{
			Id: spec.id, Name: fmt.Sprintf("channel-%d", spec.id), Type: constant.ChannelTypeOpenAI,
			Key: "test-only", Status: common.ChannelStatusEnabled, Models: modelName, Group: spec.group,
			Priority: common.GetPointer(spec.priority), Weight: common.GetPointer(uint(1)),
		}
		require.NoError(t, db.Create(&channel).Error)
		require.NoError(t, channel.AddAbilities(db))
	}
	attempts := func(t *testing.T, group string, count int) []int {
		ctx := newPinRetryContext()
		retry := &service.RetryParam{Ctx: ctx, TokenGroup: group, ModelName: modelName, Retry: common.GetPointer(0)}
		var ids []int
		for ; len(ids) < count; retry.IncreaseRetry() {
			channel, _, err := service.CacheGetRandomSatisfiedChannel(retry)
			require.NoError(t, err)
			require.NotNil(t, channel)
			service.AppendUsedChannel(ctx, channel.Id)
			ids = append(ids, channel.Id)
		}
		return ids
	}
	for _, cached := range []bool{false, true} {
		common.MemoryCacheEnabled = cached
		model.InitChannelCache()
		t.Run(fmt.Sprintf("cache=%t", cached), func(t *testing.T) {
			// Each run starts on a random channel of the top priority.
			for range 10 {
				ids := attempts(t, "default", 4)
				assert.ElementsMatch(t, []int{51, 52}, ids[:2], "the failed channel's peer at the same priority serves the first retry")
				assert.Equal(t, []int{53, 53}, ids[2:], "a lower priority follows, and is retried once every channel was tried")
			}
			assert.Equal(t, []int{54, 54, 54}, attempts(t, "solo", 3), "a group with one channel still retries it")
		})
	}
}
