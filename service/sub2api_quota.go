package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-redis/redis/v8"
)

const (
	sub2APIQuotaInterval = 5 * time.Minute
	sub2APIQuotaTimeout  = 2 * time.Minute
	sub2APIQuotaKey      = "site-insights:sub2api-quota:v1"
	sub2APIQuotaFailed   = sub2APIQuotaKey + ":failed"
	sub2APIQuotaBatch    = 100
)

var sub2APIQuotaOnce sync.Once

// Sub2APIQuotaView is the latest account snapshot and the status of its collection.
// A failed collection does not replace the last usable inventory.
type Sub2APIQuotaView struct {
	Configured bool                  `json:"configured"`
	Failed     bool                  `json:"failed"`
	Snapshot   *sub2APIQuotaSnapshot `json:"snapshot"`
}

type sub2APIQuotaSnapshot struct {
	CollectedAt time.Time             `json:"collected_at"`
	Accounts    []sub2APIQuotaAccount `json:"accounts"`
}

type sub2APIQuotaAccount struct {
	ID         int64               `json:"id"`
	Platform   string              `json:"platform"`
	Available  bool                `json:"available"`
	ReadFailed bool                `json:"read_failed,omitempty"`
	SampledAt  *time.Time          `json:"sampled_at"`
	FiveHour   *sub2APIQuotaWindow `json:"five_hour"`
	SevenDay   *sub2APIQuotaWindow `json:"seven_day"`
}

type sub2APIQuotaWindow struct {
	Utilization float64    `json:"utilization"`
	ResetsAt    *time.Time `json:"resets_at"`
}

type sub2APIInventoryAccount struct {
	ID           int64      `json:"id"`
	Platform     string     `json:"platform"`
	Type         string     `json:"type"`
	Status       string     `json:"status"`
	Schedulable  bool       `json:"schedulable"`
	ExpiresAt    *int64     `json:"expires_at"`
	RateLimit    *time.Time `json:"rate_limit_reset_at"`
	Overload     *time.Time `json:"overload_until"`
	TemporaryBan *time.Time `json:"temp_unschedulable_until"`
}

func (a sub2APIInventoryAccount) available(now time.Time) bool {
	if a.Status != "active" || !a.Schedulable || (a.ExpiresAt != nil && *a.ExpiresAt <= now.Unix()) {
		return false
	}
	for _, until := range []*time.Time{a.RateLimit, a.Overload, a.TemporaryBan} {
		if until != nil && now.Before(*until) {
			return false
		}
	}
	return true
}

type sub2APIUsageWindow struct {
	Utilization *float64   `json:"utilization"`
	Unknown     bool       `json:"utilization_unknown"`
	ResetsAt    *time.Time `json:"resets_at"`
}

func (w *sub2APIUsageWindow) observed() *sub2APIQuotaWindow {
	if w == nil || w.Unknown || w.Utilization == nil || *w.Utilization < 0 {
		return nil
	}
	return &sub2APIQuotaWindow{Utilization: *w.Utilization, ResetsAt: w.ResetsAt}
}

type sub2APIUsageObservation struct {
	SampledAt *time.Time          `json:"updated_at"`
	Error     string              `json:"error"`
	ErrorCode string              `json:"error_code"`
	FiveHour  *sub2APIUsageWindow `json:"five_hour"`
	SevenDay  *sub2APIUsageWindow `json:"seven_day"`
}

type sub2APIQuotaClient struct {
	base string
	key  string
	http *http.Client
}

func (c sub2APIQuotaClient) request(ctx context.Context, path string, body []byte, target any) error {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v1/admin/accounts"+path, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid Sub2API quota request")
	}
	req.Header.Set("x-api-key", c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return errors.New("Sub2API quota request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Sub2API quota request returned HTTP %d", res.StatusCode)
	}
	envelope := struct {
		Code *int              `json:"code"`
		Data common.RawMessage `json:"data"`
	}{}
	if err := common.DecodeJsonBody(io.LimitReader(res.Body, 2<<20), &envelope); err != nil || envelope.Code == nil || *envelope.Code != 0 || len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return errors.New("invalid Sub2API quota response")
	}
	if err := common.Unmarshal(envelope.Data, target); err != nil {
		return errors.New("invalid Sub2API quota data")
	}
	return nil
}

func (c sub2APIQuotaClient) collect(ctx context.Context, now time.Time, previous *sub2APIQuotaSnapshot) (*sub2APIQuotaSnapshot, error) {
	snapshot := &sub2APIQuotaSnapshot{CollectedAt: now, Accounts: []sub2APIQuotaAccount{}}
	seen := map[int64]bool{}
	for page := 1; ; page++ {
		var inventory struct {
			Items []sub2APIInventoryAccount `json:"items"`
			Pages int                       `json:"pages"`
		}
		if err := c.request(ctx, fmt.Sprintf("?page=%d&page_size=%d", page, sub2APIQuotaBatch), nil, &inventory); err != nil {
			return nil, err
		}
		if inventory.Items == nil || inventory.Pages < 1 || (page < inventory.Pages && len(inventory.Items) == 0) {
			return nil, errors.New("invalid Sub2API account page")
		}
		for _, account := range inventory.Items {
			if account.ID <= 0 || seen[account.ID] {
				return nil, errors.New("Sub2API account inventory changed during collection")
			}
			seen[account.ID] = true
			if (account.Platform == "anthropic" && (account.Type == "oauth" || account.Type == "setup-token")) ||
				(account.Platform == "openai" && account.Type == "oauth") {
				snapshot.Accounts = append(snapshot.Accounts, sub2APIQuotaAccount{ID: account.ID, Platform: account.Platform, Available: account.available(now)})
			}
		}
		if page >= inventory.Pages {
			break
		}
	}
	prior := map[int64]sub2APIQuotaAccount{}
	if previous != nil {
		for _, account := range previous.Accounts {
			prior[account.ID] = account
		}
	}
	for start := 0; start < len(snapshot.Accounts); start += sub2APIQuotaBatch {
		batch := snapshot.Accounts[start:min(start+sub2APIQuotaBatch, len(snapshot.Accounts))]
		ids := make([]int64, len(batch))
		for i := range batch {
			ids[i] = batch[i].ID
		}
		body, _ := common.Marshal(struct {
			IDs []int64 `json:"account_ids"`
		}{IDs: ids})
		var data struct {
			Usage  map[int64]sub2APIUsageObservation `json:"usage"`
			Errors map[int64]string                  `json:"errors"`
		}
		if err := c.request(ctx, "/usage/batch", body, &data); err != nil {
			return nil, err
		}
		if data.Usage == nil || data.Errors == nil {
			return nil, errors.New("invalid Sub2API account usage batch")
		}
		for i := range batch {
			account := &batch[i]
			usage, ok := data.Usage[account.ID]
			if !ok || data.Errors[account.ID] != "" || usage.Error != "" || usage.ErrorCode != "" {
				old := prior[account.ID]
				account.SampledAt, account.FiveHour, account.SevenDay = old.SampledAt, old.FiveHour, old.SevenDay
				account.ReadFailed = true
				continue
			}
			account.SampledAt = usage.SampledAt
			account.FiveHour, account.SevenDay = usage.FiveHour.observed(), usage.SevenDay.observed()
		}
	}
	return snapshot, nil
}

func sub2APIQuotaCredential() string {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return strings.TrimSpace(common.OptionMap["Sub2APIQuotaKey"])
}

// StartSub2APIQuotaTask polls from a master. The Redis claim spans both relay
// colors and outlives the bounded collection; a page visit cannot trigger it.
func StartSub2APIQuotaTask() {
	sub2APIQuotaOnce.Do(func() {
		if !common.IsMasterNode {
			return
		}
		client := sub2APIQuotaClient{base: "http://sub2api:8080", http: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}}
		go func() {
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for {
				client.key = sub2APIQuotaCredential()
				if strings.HasPrefix(client.key, "adm_sc_") && common.RedisEnabled && common.RDB != nil {
					runSub2APIQuotaCollection(client)
				}
				<-ticker.C
			}
		}()
	})
}

func runSub2APIQuotaCollection(client sub2APIQuotaClient) {
	ctx, cancel := context.WithTimeout(context.Background(), sub2APIQuotaTimeout)
	defer cancel()
	claimed, err := common.RDB.SetNX(ctx, sub2APIQuotaKey+":claim", "1", sub2APIQuotaInterval).Result()
	if err != nil {
		common.SysError("Sub2API quota collection could not claim Redis")
	}
	if !claimed || err != nil {
		return
	}
	view, err := readSub2APIQuota(ctx)
	if err == nil {
		var snapshot *sub2APIQuotaSnapshot
		snapshot, err = client.collect(ctx, time.Now().UTC(), view.Snapshot)
		if err == nil {
			var encoded []byte
			encoded, err = common.Marshal(snapshot)
			if err == nil {
				_, err = common.RDB.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
					pipe.Set(ctx, sub2APIQuotaKey, encoded, 0)
					pipe.Del(ctx, sub2APIQuotaFailed)
					return nil
				})
			}
		}
	}
	if err != nil {
		// The collection context may have expired while waiting for Sub2API.
		statusCtx, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		common.RDB.Set(statusCtx, sub2APIQuotaFailed, "1", 0)
		common.SysError("Sub2API quota collection failed: " + err.Error())
	}
}

func readSub2APIQuota(ctx context.Context) (Sub2APIQuotaView, error) {
	view := Sub2APIQuotaView{Configured: true}
	values, err := common.RDB.MGet(ctx, sub2APIQuotaKey, sub2APIQuotaFailed).Result()
	if err != nil {
		return view, err
	}
	view.Failed = values[1] != nil
	if raw, ok := values[0].(string); ok {
		err = common.Unmarshal([]byte(raw), &view.Snapshot)
	}
	return view, err
}

// ReadSub2APIQuota reads only the shared snapshot, never the upstream.
func ReadSub2APIQuota(ctx context.Context) (Sub2APIQuotaView, error) {
	key := sub2APIQuotaCredential()
	if key == "" {
		return Sub2APIQuotaView{}, nil
	}
	if !strings.HasPrefix(key, "adm_sc_") || !common.RedisEnabled || common.RDB == nil {
		return Sub2APIQuotaView{Configured: true, Failed: true}, nil
	}
	return readSub2APIQuota(ctx)
}
