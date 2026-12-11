package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sub2APIQuotaTestKey = "adm_sc_sub2api_quota_test_key"

var sub2APIQuotaTestNow = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

type sub2APIQuotaTestRecord struct {
	method      string
	path        string
	rawQuery    string
	apiKey      string
	contentType string
	accountIDs  []int64
}

type sub2APIQuotaTestRecorder struct {
	mu      sync.Mutex
	records []sub2APIQuotaTestRecord
}

func (r *sub2APIQuotaTestRecorder) add(record sub2APIQuotaTestRecord) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = append(r.records, record)
}

func (r *sub2APIQuotaTestRecorder) snapshot() []sub2APIQuotaTestRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]sub2APIQuotaTestRecord(nil), r.records...)
}

func sub2APIQuotaTestRecordRequest(r *http.Request) sub2APIQuotaTestRecord {
	return sub2APIQuotaTestRecord{
		method:      r.Method,
		path:        r.URL.Path,
		rawQuery:    r.URL.RawQuery,
		apiKey:      r.Header.Get("x-api-key"),
		contentType: r.Header.Get("Content-Type"),
	}
}

func sub2APIQuotaTestRecordsFor(records []sub2APIQuotaTestRecord, path string) []sub2APIQuotaTestRecord {
	var matched []sub2APIQuotaTestRecord
	for _, record := range records {
		if record.path == path {
			matched = append(matched, record)
		}
	}
	return matched
}

func startSub2APIQuotaTestServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, sub2APIQuotaClient) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server, sub2APIQuotaClient{base: server.URL, key: sub2APIQuotaTestKey, http: server.Client()}
}

func writeSub2APIQuotaTestEnvelope(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data})
}

func sub2APIQuotaTestInventoryItem(id int64, platform, accountType string) map[string]any {
	return map[string]any{
		"id":          id,
		"platform":    platform,
		"type":        accountType,
		"status":      "active",
		"schedulable": true,
		"name":        "upstream account",
		"email":       "account@example.invalid",
		"credential":  "upstream-secret",
	}
}

func TestSub2APIQuotaCollectPaginatesInventoryAndBatchesUsage(t *testing.T) {
	items := make([]map[string]any, 0, 107)
	for id := int64(1); id <= 105; id++ {
		switch id % 3 {
		case 0:
			items = append(items, sub2APIQuotaTestInventoryItem(id, "openai", "oauth"))
		case 1:
			items = append(items, sub2APIQuotaTestInventoryItem(id, "anthropic", "oauth"))
		default:
			items = append(items, sub2APIQuotaTestInventoryItem(id, "anthropic", "setup-token"))
		}
	}
	items = append(items,
		sub2APIQuotaTestInventoryItem(501, "anthropic", "api_key"),
		sub2APIQuotaTestInventoryItem(502, "gemini", "oauth"),
	)

	recorder := &sub2APIQuotaTestRecorder{}
	sourceAt := sub2APIQuotaTestNow.Add(-2 * time.Minute)
	resetsAt := sub2APIQuotaTestNow.Add(3 * time.Hour)
	_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/admin/accounts":
			recorder.add(sub2APIQuotaTestRecordRequest(r))
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if page < 1 {
				page = 1
			}
			size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
			if size != sub2APIQuotaBatch {
				t.Errorf("inventory page_size = %d, want %d", size, sub2APIQuotaBatch)
			}
			start := (page - 1) * size
			if start > len(items) {
				start = len(items)
			}
			end := min(start+size, len(items))
			writeSub2APIQuotaTestEnvelope(w, map[string]any{
				"items": items[start:end],
				"pages": (len(items) + size - 1) / size,
			})
		case "/api/v1/admin/accounts/usage/batch":
			var body struct {
				AccountIDs []int64 `json:"account_ids"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			record := sub2APIQuotaTestRecordRequest(r)
			record.accountIDs = body.AccountIDs
			recorder.add(record)
			usage := map[string]any{}
			for _, id := range body.AccountIDs {
				usage[strconv.FormatInt(id, 10)] = map[string]any{
					"updated_at": sourceAt,
					"five_hour": map[string]any{
						"utilization": float64(id % 100),
						"resets_at":   resetsAt,
					},
					"seven_day": map[string]any{"utilization": 5.5},
				}
			}
			writeSub2APIQuotaTestEnvelope(w, map[string]any{"usage": usage, "errors": map[string]string{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, nil)
	require.NoError(t, err)
	require.NotNil(t, snapshot)
	require.Len(t, snapshot.Accounts, 105)
	assert.Equal(t, sub2APIQuotaTestNow, snapshot.CollectedAt)

	assert.Equal(t, int64(1), snapshot.Accounts[0].ID)
	assert.Equal(t, "anthropic", snapshot.Accounts[0].Platform)
	assert.Equal(t, "openai", snapshot.Accounts[2].Platform)
	assert.Equal(t, int64(3), snapshot.Accounts[2].ID)
	assert.True(t, snapshot.Accounts[0].Available)
	assert.Equal(t, int64(105), snapshot.Accounts[104].ID)
	require.NotNil(t, snapshot.Accounts[0].SampledAt)
	assert.Equal(t, sourceAt, *snapshot.Accounts[0].SampledAt)

	// Zero utilization is a measured value, not a missing one.
	zero := snapshot.Accounts[99]
	require.NotNil(t, zero.FiveHour)
	assert.Zero(t, zero.FiveHour.Utilization)
	require.NotNil(t, zero.FiveHour.ResetsAt)
	assert.Equal(t, resetsAt, *zero.FiveHour.ResetsAt)
	require.NotNil(t, zero.SevenDay)
	assert.Equal(t, 5.5, zero.SevenDay.Utilization)

	for _, account := range snapshot.Accounts {
		assert.NotEqual(t, int64(501), account.ID, "non-oauth inventory accounts stay out of the snapshot")
		assert.NotEqual(t, int64(502), account.ID, "other platforms stay out of the snapshot")
	}

	records := recorder.snapshot()
	inventoryRecords := sub2APIQuotaTestRecordsFor(records, "/api/v1/admin/accounts")
	usageRecords := sub2APIQuotaTestRecordsFor(records, "/api/v1/admin/accounts/usage/batch")
	require.Len(t, inventoryRecords, 2)
	assert.Equal(t, "page=1&page_size=100", inventoryRecords[0].rawQuery)
	assert.Equal(t, "page=2&page_size=100", inventoryRecords[1].rawQuery)
	require.Len(t, usageRecords, 2)
	require.Len(t, usageRecords[0].accountIDs, 100)
	assert.Equal(t, int64(1), usageRecords[0].accountIDs[0])
	assert.Equal(t, int64(100), usageRecords[0].accountIDs[99])
	assert.Equal(t, []int64{101, 102, 103, 104, 105}, usageRecords[1].accountIDs)
	for _, record := range records {
		assert.Equal(t, sub2APIQuotaTestKey, record.apiKey)
	}
	for _, record := range usageRecords {
		assert.Equal(t, http.MethodPost, record.method)
		assert.Equal(t, "application/json", record.contentType)
	}

	encoded, err := common.Marshal(Sub2APIQuotaView{Configured: true, Snapshot: snapshot})
	require.NoError(t, err)
	// The account's name is how an operator tells accounts apart on the Root
	// page; its email field, credentials and the key never leave the server.
	assert.Equal(t, "upstream account", snapshot.Accounts[0].Name)
	for _, leaked := range []string{sub2APIQuotaTestKey, "account@example.invalid", "upstream-secret"} {
		assert.NotContains(t, string(encoded), leaked)
	}
}

func TestSub2APIQuotaCollectPreservesQuotaSemantics(t *testing.T) {
	sourceAt := sub2APIQuotaTestNow.Add(-90 * time.Second)
	futureReset := sub2APIQuotaTestNow.Add(4 * time.Hour)
	pastReset := sub2APIQuotaTestNow.Add(-30 * time.Minute)

	_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/admin/accounts":
			writeSub2APIQuotaTestEnvelope(w, map[string]any{
				"items": []any{
					sub2APIQuotaTestInventoryItem(1, "anthropic", "oauth"),
					sub2APIQuotaTestInventoryItem(2, "anthropic", "oauth"),
					sub2APIQuotaTestInventoryItem(3, "openai", "oauth"),
					sub2APIQuotaTestInventoryItem(4, "anthropic", "setup-token"),
					sub2APIQuotaTestInventoryItem(5, "openai", "oauth"),
				},
				"pages": 1,
			})
		case "/api/v1/admin/accounts/usage/batch":
			writeSub2APIQuotaTestEnvelope(w, map[string]any{
				"usage": map[string]any{
					"1": map[string]any{
						"updated_at": sourceAt,
						"five_hour": map[string]any{
							"utilization": 0.0,
							"resets_at":   futureReset,
						},
						"seven_day": map[string]any{"utilization": 0.5},
					},
					"2": map[string]any{
						"updated_at": sourceAt,
						"five_hour":  map[string]any{"resets_at": futureReset},
						"seven_day":  nil,
					},
					"3": map[string]any{
						"updated_at": sourceAt,
						"five_hour": map[string]any{
							"utilization":         55.0,
							"utilization_unknown": true,
						},
						"seven_day": map[string]any{"utilization": -1.0},
					},
					"4": map[string]any{
						"updated_at": sourceAt,
						"five_hour": map[string]any{
							"utilization": 42.0,
							"resets_at":   pastReset,
						},
						"seven_day": map[string]any{"utilization": 100.0},
					},
					"5": map[string]any{"five_hour": nil},
				},
				"errors": map[string]string{},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, nil)
	require.NoError(t, err)
	require.Len(t, snapshot.Accounts, 5)

	measured := snapshot.Accounts[0]
	require.NotNil(t, measured.SampledAt)
	assert.Equal(t, sourceAt, *measured.SampledAt, "sampled_at is the source observation time, not collection time")
	require.NotNil(t, measured.FiveHour)
	assert.Zero(t, measured.FiveHour.Utilization, "a measured zero must survive")
	require.NotNil(t, measured.FiveHour.ResetsAt)
	assert.Equal(t, futureReset, *measured.FiveHour.ResetsAt)

	missing := snapshot.Accounts[1]
	require.NotNil(t, missing.SampledAt)
	assert.Equal(t, sourceAt, *missing.SampledAt)
	assert.Nil(t, missing.FiveHour, "missing utilization stays unknown")
	assert.Nil(t, missing.SevenDay)

	unknown := snapshot.Accounts[2]
	assert.Nil(t, unknown.FiveHour, "utilization_unknown is not a measured value")
	assert.Nil(t, unknown.SevenDay, "negative utilization is not a measured value")

	stale := snapshot.Accounts[3]
	require.NotNil(t, stale.FiveHour)
	assert.Equal(t, 42.0, stale.FiveHour.Utilization, "a past reset does not infer a full window")
	require.NotNil(t, stale.FiveHour.ResetsAt)
	assert.Equal(t, pastReset, *stale.FiveHour.ResetsAt)
	assert.True(t, stale.FiveHour.ResetsAt.Before(sub2APIQuotaTestNow))
	require.NotNil(t, stale.SevenDay)
	assert.Equal(t, 100.0, stale.SevenDay.Utilization)

	unsampled := snapshot.Accounts[4]
	assert.Nil(t, unsampled.SampledAt)
	assert.Nil(t, unsampled.FiveHour)
	assert.Nil(t, unsampled.SevenDay)
}

func TestSub2APIQuotaCollectRetainsPartialFailuresAndDropsDeletedAccounts(t *testing.T) {
	oldSampled := sub2APIQuotaTestNow.Add(-time.Hour)
	oldReset := sub2APIQuotaTestNow.Add(-45 * time.Minute)
	previous := &sub2APIQuotaSnapshot{
		CollectedAt: sub2APIQuotaTestNow.Add(-10 * time.Minute),
		Accounts: []sub2APIQuotaAccount{
			{
				ID: 1, Platform: "anthropic", Available: true,
				SampledAt: &oldSampled,
				FiveHour:  &sub2APIQuotaWindow{Utilization: 10, ResetsAt: &oldReset},
				SevenDay:  &sub2APIQuotaWindow{Utilization: 20},
			},
			{
				ID: 2, Platform: "anthropic", Available: true,
				SampledAt: &oldSampled,
				FiveHour:  &sub2APIQuotaWindow{Utilization: 30},
				SevenDay:  &sub2APIQuotaWindow{Utilization: 40},
			},
			{
				ID: 3, Platform: "openai", Available: true,
				SampledAt: &oldSampled,
				FiveHour:  &sub2APIQuotaWindow{Utilization: 50},
			},
		},
	}

	newSampled := sub2APIQuotaTestNow.Add(-time.Minute)
	recorder := &sub2APIQuotaTestRecorder{}
	_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/admin/accounts":
			writeSub2APIQuotaTestEnvelope(w, map[string]any{
				"items": []any{
					sub2APIQuotaTestInventoryItem(1, "anthropic", "oauth"),
					sub2APIQuotaTestInventoryItem(2, "anthropic", "oauth"),
					sub2APIQuotaTestInventoryItem(4, "openai", "oauth"),
				},
				"pages": 1,
			})
		case "/api/v1/admin/accounts/usage/batch":
			var body struct {
				AccountIDs []int64 `json:"account_ids"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			record := sub2APIQuotaTestRecordRequest(r)
			record.accountIDs = body.AccountIDs
			recorder.add(record)
			writeSub2APIQuotaTestEnvelope(w, map[string]any{
				"usage": map[string]any{
					"1": map[string]any{
						"updated_at": newSampled,
						"five_hour":  map[string]any{"utilization": 60.0},
						"seven_day":  map[string]any{"utilization": 70.0},
					},
					"4": map[string]any{"error": "quota unavailable", "error_code": "upstream_timeout"},
				},
				"errors": map[string]string{"2": "upstream rejected the quota read"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, previous)
	require.NoError(t, err)
	require.Len(t, snapshot.Accounts, 3, "the deleted account disappears")
	assert.Equal(t, []int64{1, 2, 4}, []int64{snapshot.Accounts[0].ID, snapshot.Accounts[1].ID, snapshot.Accounts[2].ID})
	records := recorder.snapshot()
	require.Len(t, records, 1)
	assert.Equal(t, []int64{1, 2, 4}, records[0].accountIDs)

	refreshed := snapshot.Accounts[0]
	assert.False(t, refreshed.ReadFailed)
	require.NotNil(t, refreshed.SampledAt)
	assert.Equal(t, newSampled, *refreshed.SampledAt)
	require.NotNil(t, refreshed.FiveHour)
	assert.Equal(t, 60.0, refreshed.FiveHour.Utilization)
	require.NotNil(t, refreshed.SevenDay)
	assert.Equal(t, 70.0, refreshed.SevenDay.Utilization)

	failed := snapshot.Accounts[1]
	assert.True(t, failed.ReadFailed)
	require.NotNil(t, failed.SampledAt)
	assert.Equal(t, oldSampled, *failed.SampledAt, "a failed read keeps the previous sample time")
	require.NotNil(t, failed.FiveHour)
	assert.Equal(t, 30.0, failed.FiveHour.Utilization, "a failed read keeps the previous five-hour window")
	require.NotNil(t, failed.SevenDay)
	assert.Equal(t, 40.0, failed.SevenDay.Utilization, "a failed read keeps the previous seven-day window")

	failedWithoutHistory := snapshot.Accounts[2]
	assert.True(t, failedWithoutHistory.ReadFailed)
	assert.Nil(t, failedWithoutHistory.SampledAt)
	assert.Nil(t, failedWithoutHistory.FiveHour)
	assert.Nil(t, failedWithoutHistory.SevenDay)

	encoded, err := common.Marshal(failed)
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"read_failed":true`)
}

func TestSub2APIQuotaCollectRejectsDuplicateInventory(t *testing.T) {
	cases := []struct {
		name  string
		pages [][]int64
	}{
		{name: "same page", pages: [][]int64{{7, 7}}},
		{name: "later page", pages: [][]int64{{7}, {8, 7}}},
		{name: "non-positive id", pages: [][]int64{{0}}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			usageCalls := 0
			_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/admin/accounts":
					page, _ := strconv.Atoi(r.URL.Query().Get("page"))
					if page < 1 || page > len(testCase.pages) {
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					items := make([]any, 0, len(testCase.pages[page-1]))
					for _, id := range testCase.pages[page-1] {
						items = append(items, sub2APIQuotaTestInventoryItem(id, "anthropic", "oauth"))
					}
					writeSub2APIQuotaTestEnvelope(w, map[string]any{"items": items, "pages": len(testCase.pages)})
				case "/api/v1/admin/accounts/usage/batch":
					usageCalls++
					w.WriteHeader(http.StatusInternalServerError)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			})

			snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, nil)
			require.Error(t, err)
			assert.Nil(t, snapshot)
			assert.Contains(t, err.Error(), "inventory changed")
			assert.Zero(t, usageCalls, "a broken inventory never reaches the usage endpoint")
		})
	}
}

func TestSub2APIQuotaCollectAcceptsEmptyInventory(t *testing.T) {
	usageCalls := 0
	_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/admin/accounts":
			writeSub2APIQuotaTestEnvelope(w, map[string]any{"items": []any{}, "pages": 1})
		case "/api/v1/admin/accounts/usage/batch":
			usageCalls++
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, nil)
	require.NoError(t, err)
	require.NotNil(t, snapshot)
	assert.Empty(t, snapshot.Accounts)
	assert.NotNil(t, snapshot.Accounts)
	assert.Equal(t, sub2APIQuotaTestNow, snapshot.CollectedAt)
	assert.Zero(t, usageCalls)

	encoded, err := common.Marshal(snapshot)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), `"accounts":null`)
}

func TestSub2APIQuotaRequestRejectsFailures(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{name: "unauthorized", status: http.StatusUnauthorized, body: `{"code":401}`, want: "HTTP 401"},
		{name: "server error", status: http.StatusInternalServerError, body: `{"code":500}`, want: "HTTP 500"},
		{name: "malformed body", status: http.StatusOK, body: `{"code":0,"data":`, want: "invalid Sub2API quota response"},
		{name: "nonzero code", status: http.StatusOK, body: `{"code":2,"data":{}}`, want: "invalid Sub2API quota response"},
		{name: "missing code", status: http.StatusOK, body: `{"data":{}}`, want: "invalid Sub2API quota response"},
		{name: "missing data", status: http.StatusOK, body: `{"code":0}`, want: "invalid Sub2API quota response"},
		{name: "null data", status: http.StatusOK, body: `{"code":0,"data":null}`, want: "invalid Sub2API quota response"},
		{name: "data of the wrong shape", status: http.StatusOK, body: `{"code":0,"data":{"items":"not-a-list"}}`, want: "invalid Sub2API quota data"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, sub2APIQuotaTestKey, r.Header.Get("x-api-key"))
				w.WriteHeader(testCase.status)
				_, _ = w.Write([]byte(testCase.body))
			}))
			t.Cleanup(server.Close)
			client := sub2APIQuotaClient{base: server.URL, key: sub2APIQuotaTestKey, http: server.Client()}
			var target struct {
				Items []sub2APIInventoryAccount `json:"items"`
				Pages int                       `json:"pages"`
			}
			err := client.request(context.Background(), "?page=1&page_size=100", nil, &target)
			require.Error(t, err)
			assert.Contains(t, err.Error(), testCase.want)
		})
	}

	t.Run("network failure", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		client := sub2APIQuotaClient{base: server.URL, key: sub2APIQuotaTestKey, http: server.Client()}
		server.Close()
		err := client.request(context.Background(), "?page=1&page_size=100", nil, &struct{}{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Sub2API quota request failed")
	})
}

func TestSub2APIQuotaCollectRejectsInvalidInventory(t *testing.T) {
	cases := []struct {
		name  string
		items any
		pages int
	}{
		{name: "null items", items: nil, pages: 1},
		{name: "zero pages", items: []any{}, pages: 0},
		{name: "empty page before the last", items: []any{}, pages: 2},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			usageCalls := 0
			_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/admin/accounts":
					writeSub2APIQuotaTestEnvelope(w, map[string]any{"items": testCase.items, "pages": testCase.pages})
				case "/api/v1/admin/accounts/usage/batch":
					usageCalls++
					w.WriteHeader(http.StatusInternalServerError)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			})
			snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, nil)
			require.Error(t, err)
			assert.Nil(t, snapshot)
			assert.Contains(t, err.Error(), "invalid Sub2API account page")
			assert.Zero(t, usageCalls)
		})
	}
}

func TestSub2APIQuotaCollectRejectsMalformedUsageBatch(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "null usage", body: `{"code":0,"data":{"usage":null,"errors":{}}}`},
		{name: "null errors", body: `{"code":0,"data":{"usage":{},"errors":null}}`},
		{name: "missing usage", body: `{"code":0,"data":{"errors":{}}}`},
		{name: "missing errors", body: `{"code":0,"data":{"usage":{}}}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/admin/accounts":
					writeSub2APIQuotaTestEnvelope(w, map[string]any{
						"items": []any{sub2APIQuotaTestInventoryItem(1, "anthropic", "oauth")},
						"pages": 1,
					})
				case "/api/v1/admin/accounts/usage/batch":
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(testCase.body))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			})
			snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, nil)
			require.Error(t, err)
			assert.Nil(t, snapshot)
			assert.Contains(t, err.Error(), "invalid Sub2API account usage batch")
		})
	}
}

func TestSub2APIAvailabilityRules(t *testing.T) {
	future := sub2APIQuotaTestNow.Add(time.Hour)
	past := sub2APIQuotaTestNow.Add(-time.Hour)
	cases := []struct {
		name   string
		mutate func(*sub2APIInventoryAccount)
		want   bool
	}{
		{name: "active and schedulable", mutate: func(*sub2APIInventoryAccount) {}, want: true},
		{name: "active without expiration", mutate: func(*sub2APIInventoryAccount) {}, want: true},
		{name: "disabled status", mutate: func(a *sub2APIInventoryAccount) { a.Status = "disabled" }, want: false},
		{name: "unschedulable", mutate: func(a *sub2APIInventoryAccount) { a.Schedulable = false }, want: false},
		{name: "expires in the future", mutate: func(a *sub2APIInventoryAccount) {
			a.ExpiresAt = ptrValue(sub2APIQuotaTestNow.Add(time.Minute).Unix())
		}, want: true},
		{name: "expires now", mutate: func(a *sub2APIInventoryAccount) {
			a.ExpiresAt = ptrValue(sub2APIQuotaTestNow.Unix())
		}, want: false},
		{name: "expired", mutate: func(a *sub2APIInventoryAccount) {
			a.ExpiresAt = ptrValue(past.Unix())
		}, want: false},
		{name: "rate limited", mutate: func(a *sub2APIInventoryAccount) { a.RateLimit = &future }, want: false},
		{name: "rate limit elapsed", mutate: func(a *sub2APIInventoryAccount) { a.RateLimit = &past }, want: true},
		{name: "overloaded", mutate: func(a *sub2APIInventoryAccount) { a.Overload = &future }, want: false},
		{name: "temporarily banned", mutate: func(a *sub2APIInventoryAccount) { a.TemporaryBan = &future }, want: false},
		{name: "ban elapsed", mutate: func(a *sub2APIInventoryAccount) { a.TemporaryBan = &past }, want: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			account := sub2APIInventoryAccount{Status: "active", Schedulable: true}
			testCase.mutate(&account)
			assert.Equal(t, testCase.want, account.available(sub2APIQuotaTestNow))
		})
	}
}

func useSub2APIQuotaTestRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	previousEnabled, previousClient := common.RedisEnabled, common.RDB
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	common.RedisEnabled, common.RDB = true, client
	t.Cleanup(func() {
		_ = client.Close()
		common.RedisEnabled, common.RDB = previousEnabled, previousClient
	})
	return server, client
}

func setSub2APIQuotaTestOption(t *testing.T, key string) {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	previous := common.OptionMap
	common.OptionMap = map[string]string{}
	if key != "" {
		common.OptionMap["Sub2APIQuotaKey"] = key
	}
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = previous
		common.OptionMapRWMutex.Unlock()
	})
}

type sub2APIQuotaTestUpstream struct {
	mu             sync.Mutex
	fail           bool
	utilization    float64
	sourceAt       time.Time
	inventoryCalls int
	usageCalls     int
}

func (u *sub2APIQuotaTestUpstream) handler(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch r.URL.Path {
	case "/api/v1/admin/accounts":
		u.inventoryCalls++
		if u.fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		writeSub2APIQuotaTestEnvelope(w, map[string]any{
			"items": []any{sub2APIQuotaTestInventoryItem(1, "anthropic", "oauth")},
			"pages": 1,
		})
	case "/api/v1/admin/accounts/usage/batch":
		u.usageCalls++
		if u.fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		writeSub2APIQuotaTestEnvelope(w, map[string]any{
			"usage": map[string]any{
				"1": map[string]any{
					"updated_at": u.sourceAt,
					"five_hour":  map[string]any{"utilization": u.utilization, "resets_at": u.sourceAt.Add(time.Hour)},
					"seven_day":  map[string]any{"utilization": 12.5},
				},
			},
			"errors": map[string]string{},
		})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (u *sub2APIQuotaTestUpstream) set(fail bool, utilization float64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.fail = fail
	u.utilization = utilization
}

func (u *sub2APIQuotaTestUpstream) calls() (int, int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.inventoryCalls, u.usageCalls
}

func TestSub2APIQuotaRunClaimsCollectionAcrossRunners(t *testing.T) {
	redisServer, redisClient := useSub2APIQuotaTestRedis(t)
	upstream := &sub2APIQuotaTestUpstream{utilization: 25, sourceAt: time.Now().UTC().Truncate(time.Second)}
	httpServer, clientA := startSub2APIQuotaTestServer(t, upstream.handler)
	clientB := sub2APIQuotaClient{base: httpServer.URL, key: sub2APIQuotaTestKey, http: httpServer.Client()}
	ctx := context.Background()

	runSub2APIQuotaCollection(clientA)
	inventoryCalls, usageCalls := upstream.calls()
	assert.Equal(t, 1, inventoryCalls)
	assert.Equal(t, 1, usageCalls)
	require.NoError(t, redisClient.Get(ctx, sub2APIQuotaKey+":claim").Err())
	require.NoError(t, redisClient.Get(ctx, sub2APIQuotaKey).Err())

	// A second runner inside the claim window must not collect again.
	runSub2APIQuotaCollection(clientB)
	inventoryCalls, usageCalls = upstream.calls()
	assert.Equal(t, 1, inventoryCalls)
	assert.Equal(t, 1, usageCalls)
	assert.Greater(t, redisServer.TTL(sub2APIQuotaKey+":claim"), time.Duration(0))

	redisServer.FastForward(sub2APIQuotaInterval + time.Second)
	runSub2APIQuotaCollection(clientB)
	inventoryCalls, usageCalls = upstream.calls()
	assert.Equal(t, 2, inventoryCalls)
	assert.Equal(t, 2, usageCalls)
}

func TestSub2APIQuotaRunKeepsSnapshotOnFailure(t *testing.T) {
	redisServer, redisClient := useSub2APIQuotaTestRedis(t)
	upstream := &sub2APIQuotaTestUpstream{utilization: 25, sourceAt: time.Now().UTC().Truncate(time.Second)}
	_, client := startSub2APIQuotaTestServer(t, upstream.handler)
	ctx := context.Background()

	runSub2APIQuotaCollection(client)
	view, err := readSub2APIQuota(ctx)
	require.NoError(t, err)
	assert.False(t, view.Failed)
	require.NotNil(t, view.Snapshot)
	require.Len(t, view.Snapshot.Accounts, 1)
	require.NotNil(t, view.Snapshot.Accounts[0].FiveHour)
	assert.Equal(t, 25.0, view.Snapshot.Accounts[0].FiveHour.Utilization)
	rawSnapshot, err := redisClient.Get(ctx, sub2APIQuotaKey).Result()
	require.NoError(t, err)
	successfulCollectedAt := view.Snapshot.CollectedAt

	redisServer.FastForward(sub2APIQuotaInterval + time.Second)
	upstream.set(true, 0)
	runSub2APIQuotaCollection(client)
	view, err = readSub2APIQuota(ctx)
	require.NoError(t, err)
	assert.True(t, view.Failed)
	require.NotNil(t, view.Snapshot)
	require.Len(t, view.Snapshot.Accounts, 1)
	assert.Equal(t, successfulCollectedAt, view.Snapshot.CollectedAt, "a failed collection does not replace the last snapshot")
	rawAfterFailure, err := redisClient.Get(ctx, sub2APIQuotaKey).Result()
	require.NoError(t, err)
	assert.Equal(t, rawSnapshot, rawAfterFailure)
	exists, err := redisClient.Exists(ctx, sub2APIQuotaFailed).Result()
	require.NoError(t, err)
	assert.Equal(t, int64(1), exists)

	redisServer.FastForward(sub2APIQuotaInterval + time.Second)
	upstream.set(false, 75)
	runSub2APIQuotaCollection(client)
	view, err = readSub2APIQuota(ctx)
	require.NoError(t, err)
	assert.False(t, view.Failed, "a successful collection clears the failure marker")
	require.NotNil(t, view.Snapshot)
	require.Len(t, view.Snapshot.Accounts, 1)
	require.NotNil(t, view.Snapshot.Accounts[0].FiveHour)
	assert.Equal(t, 75.0, view.Snapshot.Accounts[0].FiveHour.Utilization)
	exists, err = redisClient.Exists(ctx, sub2APIQuotaFailed).Result()
	require.NoError(t, err)
	assert.Zero(t, exists)
}

func TestSub2APIQuotaReadReadsSharedSnapshotOnly(t *testing.T) {
	setSub2APIQuotaTestOption(t, sub2APIQuotaTestKey)
	_, redisClient := useSub2APIQuotaTestRedis(t)
	ctx := context.Background()
	staleCollectedAt := sub2APIQuotaTestNow.Add(-time.Hour)
	snapshot := &sub2APIQuotaSnapshot{
		CollectedAt: staleCollectedAt,
		Accounts: []sub2APIQuotaAccount{
			{ID: 7, Platform: "anthropic", Available: true},
		},
	}
	encoded, err := common.Marshal(snapshot)
	require.NoError(t, err)
	require.NoError(t, redisClient.Set(ctx, sub2APIQuotaKey, encoded, 0).Err())
	require.NoError(t, redisClient.Set(ctx, sub2APIQuotaFailed, "1", 0).Err())
	keysBefore, err := redisClient.Keys(ctx, "*").Result()
	require.NoError(t, err)

	view, err := ReadSub2APIQuota(ctx)
	require.NoError(t, err)
	assert.True(t, view.Configured)
	assert.True(t, view.Failed)
	require.NotNil(t, view.Snapshot)
	assert.Equal(t, staleCollectedAt, view.Snapshot.CollectedAt)
	require.Len(t, view.Snapshot.Accounts, 1)
	assert.Equal(t, int64(7), view.Snapshot.Accounts[0].ID)

	keysAfter, err := redisClient.Keys(ctx, "*").Result()
	require.NoError(t, err)
	assert.ElementsMatch(t, keysBefore, keysAfter, "reading a stale snapshot touches nothing")
	assert.NotContains(t, keysAfter, sub2APIQuotaKey+":claim", "a page read never triggers a collection")

	require.NoError(t, redisClient.Del(ctx, sub2APIQuotaFailed).Err())
	view, err = ReadSub2APIQuota(ctx)
	require.NoError(t, err)
	assert.False(t, view.Failed)

	require.NoError(t, redisClient.Set(ctx, sub2APIQuotaKey, []byte("{"), 0).Err())
	view, err = ReadSub2APIQuota(ctx)
	require.Error(t, err)
	assert.True(t, view.Configured)

	common.RedisEnabled = false
	view, err = ReadSub2APIQuota(ctx)
	require.NoError(t, err)
	assert.Equal(t, Sub2APIQuotaView{Configured: true, Failed: true}, view)
}

func TestSub2APIQuotaReadWithoutConfiguration(t *testing.T) {
	previousEnabled, previousClient := common.RedisEnabled, common.RDB
	common.RedisEnabled, common.RDB = false, nil
	t.Cleanup(func() {
		common.RedisEnabled, common.RDB = previousEnabled, previousClient
	})

	setSub2APIQuotaTestOption(t, "")
	view, err := ReadSub2APIQuota(context.Background())
	require.NoError(t, err)
	assert.Equal(t, Sub2APIQuotaView{}, view)

	setSub2APIQuotaTestOption(t, "plain-unscoped-key")
	view, err = ReadSub2APIQuota(context.Background())
	require.NoError(t, err)
	assert.Equal(t, Sub2APIQuotaView{Configured: true, Failed: true}, view)
}

func TestSub2APIQuotaCredentialUsesOptionMap(t *testing.T) {
	setSub2APIQuotaTestOption(t, "  adm_sc_trimmed_key  ")
	assert.Equal(t, "adm_sc_trimmed_key", sub2APIQuotaCredential())

	setSub2APIQuotaTestOption(t, "   ")
	assert.Empty(t, sub2APIQuotaCredential())

	common.OptionMapRWMutex.Lock()
	common.OptionMap = nil
	common.OptionMapRWMutex.Unlock()
	assert.Empty(t, sub2APIQuotaCredential())
}

// The cc-bridge tunnels are anthropic API key accounts, and the pool tab must
// show them: Sub2API probes their /usage, so they carry windows like OAuth
// accounts. An openai API key account is not collected yet.
func TestSub2APIQuotaCollectsAnthropicAPIKeyAccounts(t *testing.T) {
	items := []map[string]any{
		sub2APIQuotaTestInventoryItem(901, "anthropic", "apikey"),
		sub2APIQuotaTestInventoryItem(902, "anthropic", "oauth"),
		sub2APIQuotaTestInventoryItem(903, "openai", "apikey"),
		sub2APIQuotaTestInventoryItem(904, "anthropic", "setup-token"),
	}

	_, client := startSub2APIQuotaTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/admin/accounts":
			writeSub2APIQuotaTestEnvelope(w, map[string]any{"items": items, "pages": 1})
		case "/api/v1/admin/accounts/usage/batch":
			var body struct {
				AccountIDs []int64 `json:"account_ids"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			usage := map[string]any{}
			for _, id := range body.AccountIDs {
				usage[strconv.FormatInt(id, 10)] = map[string]any{
					"updated_at": sub2APIQuotaTestNow.Add(-time.Minute),
					"five_hour":  map[string]any{"utilization": 42.5},
				}
			}
			writeSub2APIQuotaTestEnvelope(w, map[string]any{"usage": usage, "errors": map[string]string{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	snapshot, err := client.collect(context.Background(), sub2APIQuotaTestNow, nil)
	require.NoError(t, err)
	require.NotNil(t, snapshot)

	byID := map[int64]sub2APIQuotaAccount{}
	for _, account := range snapshot.Accounts {
		byID[account.ID] = account
	}

	tunnel, ok := byID[901]
	require.True(t, ok, "the anthropic apikey tunnel account is collected")
	assert.Equal(t, "apikey", tunnel.Type)
	assert.True(t, tunnel.Available)
	require.NotNil(t, tunnel.FiveHour)
	assert.Equal(t, 42.5, tunnel.FiveHour.Utilization)

	assert.Contains(t, byID, int64(902), "anthropic oauth accounts stay collected")
	assert.Contains(t, byID, int64(904), "anthropic setup-token accounts stay collected")
	assert.NotContains(t, byID, int64(903), "openai apikey accounts stay out until they report windows")
}
