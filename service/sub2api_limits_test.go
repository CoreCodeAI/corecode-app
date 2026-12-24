package service

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSub2APILimitsRequests(t *testing.T) {
	const answer = `{"code":0,"message":"success","data":{
		"platforms":[{"platform":"anthropic","limits":{"5h":{"min":60,"max":70},"7d":null},"concurrency":4,"fallback_percent":99}],
		"accounts":[{"id":7,"platform":"anthropic","limits":{"5h":null,"7d":null},"concurrency":null,"effective":{
			"5h":{"min":60,"max":70,"percent":64,"source":"platform"},
			"7d":{"min":99,"max":99,"percent":99,"source":"platform_fixed"}},"effective_concurrency":3}]}}`
	concurrency := 5
	change := Sub2APILimits{Limits: Sub2APIWindowLimits{FiveHour: &Sub2APIWindowLimit{Min: 60, Max: 70}}}
	both := change
	both.Concurrency = &concurrency
	for _, tc := range []struct {
		name, method, path string
		change             any
		body               string
	}{
		{"read", http.MethodGet, "/accounts/limits", nil, ""},
		{"write names what inherits", http.MethodPut, "/accounts/7/limits", change, `{"limits":{"5h":{"min":60,"max":70},"7d":null},"concurrency":null}`},
		{"write carries the concurrency", http.MethodPut, "/accounts/7/limits", both, `{"limits":{"5h":{"min":60,"max":70},"7d":null},"concurrency":5}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				assert.Equal(t, tc.method, r.Method)
				assert.Equal(t, "/api/v1/admin"+tc.path, r.URL.Path)
				assert.Equal(t, sub2APIQuotaTestKey, r.Header.Get("x-api-key"))
				if tc.body == "" {
					assert.Empty(t, body)
				} else {
					assert.JSONEq(t, tc.body, string(body))
				}
				_, _ = io.WriteString(w, answer)
			})
			view, err := client.limits(context.Background(), tc.method, tc.path, tc.change)
			require.NoError(t, err)
			encoded, err := common.Marshal(view)
			require.NoError(t, err)
			assert.JSONEq(t, `{
				"platforms":[{"platform":"anthropic","limits":{"5h":{"min":60,"max":70},"7d":null},"concurrency":4,"fallback_percent":99}],
				"accounts":[{"id":7,"platform":"anthropic","limits":{"5h":null,"7d":null},"concurrency":null,"effective":{
					"5h":{"min":60,"max":70,"percent":64,"source":"platform"},
					"7d":{"min":99,"max":99,"percent":99,"source":"platform_fixed"}},"effective_concurrency":3}]}`, string(encoded))
		})
	}
}

// The three calls the console's routes make, each to its own Sub2API route.
func TestSub2APILimitsRoutes(t *testing.T) {
	setSub2APIQuotaTestOption(t, sub2APIQuotaTestKey)
	var got string
	server, _ := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.Path + " " + string(body)
		_, _ = io.WriteString(w, `{"code":0,"data":{"platforms":[],"accounts":[]}}`)
	})
	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	http.DefaultTransport = &http.Transport{Proxy: http.ProxyURL(target)}

	concurrency := 5
	limits := Sub2APILimits{Concurrency: &concurrency}
	_, err = ReadSub2APILimits(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "GET /api/v1/admin/accounts/limits ", got)
	_, err = SetSub2APIPlatformLimits(context.Background(), "anthropic", limits)
	require.NoError(t, err)
	assert.Equal(t, `PUT /api/v1/admin/accounts/limits {"platform":"anthropic","limits":{"5h":null,"7d":null},"concurrency":5}`, got)
	_, err = SetSub2APIAccountLimits(context.Background(), 7, limits)
	require.NoError(t, err)
	assert.Equal(t, `PUT /api/v1/admin/accounts/7/limits {"limits":{"5h":null,"7d":null},"concurrency":5}`, got)
}

func TestSub2APILimitsExplainsRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		status       int
		want         string
	}{
		{"key without the write permission", http.MethodPut, http.StatusForbidden, "The Sub2API key cannot change limits."},
		{"account the key cannot reach", http.MethodPut, http.StatusNotFound, "Sub2API has no such account"},
		{"release without limits", http.MethodGet, http.StatusNotFound, "This Sub2API version cannot set limits yet."},
		{"other refusal", http.MethodPut, http.StatusBadRequest, "Sub2API refused the request (HTTP 400)."},
		{"lost connection", http.MethodPut, 0, "Sub2API did not answer."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
				if tc.status == 0 {
					panic(http.ErrAbortHandler)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, `{"code":1,"message":"PRIVATE"}`)
			})
			var change any
			if tc.method == http.MethodPut {
				change = map[string]any{}
			}
			_, err := client.limits(context.Background(), tc.method, "/accounts/limits", change)
			require.ErrorContains(t, err, tc.want)
			assert.NotContains(t, err.Error(), "PRIVATE")
			var message *common.Message
			assert.ErrorAs(t, err, &message, "the console translates the answer")
		})
	}
}

func TestSub2APILimitsValid(t *testing.T) {
	for _, tc := range []struct {
		minimum, maximum int
		want             bool
	}{{60, 70, true}, {1, 100, true}, {80, 80, true}, {0, 70, false}, {60, 101, false}, {70, 60, false}} {
		limit := &Sub2APIWindowLimit{Min: tc.minimum, Max: tc.maximum}
		assert.Equal(t, tc.want, Sub2APILimits{Limits: Sub2APIWindowLimits{FiveHour: limit}}.Valid(), "%d-%d", tc.minimum, tc.maximum)
		assert.Equal(t, tc.want, Sub2APILimits{Limits: Sub2APIWindowLimits{SevenDay: limit}}.Valid(), "%d-%d", tc.minimum, tc.maximum)
	}
	for concurrency, want := range map[int]bool{-1: false, 0: false, 1: true, 1000: true, 1001: false} {
		assert.Equal(t, want, Sub2APILimits{Concurrency: &concurrency}.Valid(), concurrency)
	}
	assert.True(t, Sub2APILimits{}.Valid(), "no limit of its own is a valid choice")
}
