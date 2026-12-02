package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newDerouterChannel stores an Anthropic channel on derouter's model host whose
// balance is read from a local stand-in for derouter's management API.
func newDerouterChannel(t *testing.T, answer string, status int) (*model.Channel, *[]string) {
	t.Helper()
	setupSub2APIBalanceTest(t)
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		assert.Equal(t, "Bearer sk-ant-account", r.Header.Get("Authorization"))
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	original := derouterBalanceURL
	derouterBalanceURL = server.URL + "/balance"
	t.Cleanup(func() { derouterBalanceURL = original })

	baseURL := "https://api-direct.derouter.ai/proxy"
	channel := &model.Channel{
		Type:          constant.ChannelTypeAnthropic,
		BaseURL:       &baseURL,
		Key:           "sk-ant-account",
		Name:          "Derouter",
		Status:        common.ChannelStatusEnabled,
		Balance:       300,
		OtherSettings: `{"balance_source":"derouter"}`,
	}
	require.NoError(t, model.DB.Create(channel).Error)
	return channel, &paths
}

func TestDerouterBalanceSourceStoresTheAvailableBalance(t *testing.T) {
	// The shape derouter documents for GET /balance.
	channel, paths := newDerouterChannel(t, `{"balance":"100.0000","locked_balance":"20.0000","available":"80.0000"}`, http.StatusOK)

	result, err := updateChannelBalance(channel)
	require.NoError(t, err)
	assert.Equal(t, []string{"/balance"}, *paths)
	assert.InDelta(t, 80, result.Balance, 1e-9)

	stored, err := model.GetChannelById(channel.Id, true)
	require.NoError(t, err)
	assert.InDelta(t, 80, stored.Balance, 1e-9)
}

func TestDerouterBalanceSourceKeepsTheStoredBalanceWhenTheAnswerIsUnusable(t *testing.T) {
	for name, tc := range map[string]struct {
		answer string
		status int
	}{
		"client key refused": {`{"error":"account key required"}`, http.StatusUnauthorized},
		"no available field": {`{"balance":"100.0000"}`, http.StatusOK},
		"not a number":       {`{"available":"n/a"}`, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			channel, _ := newDerouterChannel(t, tc.answer, tc.status)

			_, err := updateChannelBalance(channel)
			require.Error(t, err)

			stored, err := model.GetChannelById(channel.Id, true)
			require.NoError(t, err)
			assert.InDelta(t, 300, stored.Balance, 1e-9)
			assert.Equal(t, common.ChannelStatusEnabled, stored.Status)
		})
	}
}
