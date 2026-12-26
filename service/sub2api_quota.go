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
	// Groups is nil when the credential cannot read groups.
	Groups []sub2APIPoolGroup `json:"groups"`
	// Missing names the optional reads that failed, such as "stats" without
	// accounts.stats.read; the figures they feed are absent, not zero.
	Missing []string `json:"missing"`
	// Hours is the pool's spend and quota left by hour, oldest first.
	Hours []sub2APIPoolHour `json:"hours"`
}

type sub2APIQuotaAccount struct {
	ID                 int64               `json:"id"`
	Name               string              `json:"name"`
	Platform           string              `json:"platform"`
	Type               string              `json:"type"`
	Available          bool                `json:"available"`
	Blocked            string              `json:"blocked,omitempty"`
	BlockedTill        *time.Time          `json:"blocked_until,omitempty"`
	Concurrency        int                 `json:"concurrency"`
	CurrentConcurrency int                 `json:"current_concurrency"`
	Priority           int                 `json:"priority"`
	GroupIDs           []int64             `json:"group_ids"`
	ReadFailed         bool                `json:"read_failed,omitempty"`
	SampledAt          *time.Time          `json:"sampled_at"`
	FiveHour           *sub2APIQuotaWindow `json:"five_hour"`
	SevenDay           *sub2APIQuotaWindow `json:"seven_day"`
	SevenDayFable      *sub2APIQuotaWindow `json:"seven_day_fable,omitempty"`
	SevenDaySonnet     *sub2APIQuotaWindow `json:"seven_day_sonnet,omitempty"`
	NeedsReauth        bool                `json:"needs_reauth,omitempty"`
	Banned             bool                `json:"banned,omitempty"`
	// Today and Daily need accounts.stats.read; Daily is oldest first.
	Today *sub2APIPoolDay  `json:"today,omitempty"`
	Daily []sub2APIPoolDay `json:"daily,omitempty"`
	// Spend is the window cost the account added in each recent hour.
	Spend []sub2APIPoolSpend `json:"spend,omitempty"`
}

type sub2APIQuotaWindow struct {
	Utilization float64    `json:"utilization"`
	ResetsAt    *time.Time `json:"resets_at"`
	// Cost and Requests are what Sub2API logged in the window so far; they
	// need accounts.stats.read.
	Cost     *float64 `json:"cost,omitempty"`
	Requests *int64   `json:"requests,omitempty"`
	// The window's first reading, which capacity is measured from.
	BaseUtilization *float64 `json:"base_utilization,omitempty"`
	BaseCost        *float64 `json:"base_cost,omitempty"`
	// CapacityUSD is what the whole window holds in logged cost, measured in
	// this window ("window") or carried from an earlier one ("earlier").
	CapacityUSD    *float64 `json:"capacity_usd,omitempty"`
	CapacitySource string   `json:"capacity_source,omitempty"`
	// EarlierCapacityUSD is the last window's figure, the fallback until
	// this window measures its own.
	EarlierCapacityUSD *float64 `json:"earlier_capacity_usd,omitempty"`
}

type sub2APIInventoryAccount struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Concurrency        int        `json:"concurrency"`
	CurrentConcurrency int        `json:"current_concurrency"`
	Priority           int        `json:"priority"`
	GroupIDs           []int64    `json:"group_ids"`
	Platform           string     `json:"platform"`
	Type               string     `json:"type"`
	Status             string     `json:"status"`
	Schedulable        bool       `json:"schedulable"`
	ExpiresAt          *int64     `json:"expires_at"`
	RateLimit          *time.Time `json:"rate_limit_reset_at"`
	Overload           *time.Time `json:"overload_until"`
	TemporaryBan       *time.Time `json:"temp_unschedulable_until"`
}

func (a sub2APIInventoryAccount) available(now time.Time) bool {
	reason, _ := a.blocked(now)
	return reason == ""
}

// blocked names why the account takes no traffic now, and until when if the
// block lifts by itself; an empty reason means it is schedulable.
func (a sub2APIInventoryAccount) blocked(now time.Time) (string, *time.Time) {
	switch {
	case a.Status != "active":
		if a.Status == "error" {
			return "error", nil
		}
		return "disabled", nil
	case !a.Schedulable:
		return "unschedulable", nil
	case a.ExpiresAt != nil && *a.ExpiresAt <= now.Unix():
		return "expired", nil
	}
	for _, block := range []struct {
		reason string
		until  *time.Time
	}{{"rate_limited", a.RateLimit}, {"overloaded", a.Overload}, {"cooling", a.TemporaryBan}} {
		if block.until != nil && now.Before(*block.until) {
			return block.reason, block.until
		}
	}
	return "", nil
}

type sub2APIUsageWindow struct {
	Utilization *float64   `json:"utilization"`
	Unknown     bool       `json:"utilization_unknown"`
	ResetsAt    *time.Time `json:"resets_at"`
	Stats       *struct {
		Requests int64   `json:"requests"`
		Cost     float64 `json:"cost"`
	} `json:"window_stats"`
}

func (w *sub2APIUsageWindow) observed() *sub2APIQuotaWindow {
	if w == nil || w.Unknown || w.Utilization == nil || *w.Utilization < 0 {
		return nil
	}
	window := &sub2APIQuotaWindow{Utilization: *w.Utilization, ResetsAt: w.ResetsAt}
	if w.Stats != nil && w.Stats.Cost >= 0 {
		cost, requests := w.Stats.Cost, w.Stats.Requests
		window.Cost, window.Requests = &cost, &requests
	}
	return window
}

type sub2APIUsageObservation struct {
	SampledAt      *time.Time          `json:"updated_at"`
	Error          string              `json:"error"`
	ErrorCode      string              `json:"error_code"`
	FiveHour       *sub2APIUsageWindow `json:"five_hour"`
	SevenDay       *sub2APIUsageWindow `json:"seven_day"`
	SevenDayFable  *sub2APIUsageWindow `json:"seven_day_fable"`
	SevenDaySonnet *sub2APIUsageWindow `json:"seven_day_sonnet"`
	NeedsReauth    bool                `json:"needs_reauth"`
	Banned         bool                `json:"is_banned"`
}

type sub2APIQuotaClient struct {
	base string
	key  string
	http *http.Client
}

func newSub2APIQuotaClient(key string) sub2APIQuotaClient {
	return sub2APIQuotaClient{base: "http://sub2api:8080", key: key, http: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// sub2APIStatusError is the HTTP status of an answer other than 200.
type sub2APIStatusError int

func (status sub2APIStatusError) Error() string {
	return fmt.Sprintf("Sub2API quota request returned HTTP %d", int(status))
}

func (c sub2APIQuotaClient) request(ctx context.Context, path string, body []byte, target any) error {
	return c.admin(ctx, "/accounts"+path, body, target)
}

// admin calls one Sub2API admin route; path starts after /api/v1/admin.
func (c sub2APIQuotaClient) admin(ctx context.Context, path string, body []byte, target any) error {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	return c.call(ctx, method, path, body, target)
}

func (c sub2APIQuotaClient) call(ctx context.Context, method, path string, body []byte, target any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v1/admin"+path, bytes.NewReader(body))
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
		return sub2APIStatusError(res.StatusCode)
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
			// Anthropic API key accounts include the cc-bridge tunnels: Sub2API
			// probes their /usage, so they report windows like OAuth accounts.
			// An official API key account without a base URL reports no window
			// and shows as unmeasured, which is the honest reading.
			if (account.Platform == "anthropic" && (account.Type == "oauth" || account.Type == "setup-token" || account.Type == "apikey")) ||
				(account.Platform == "openai" && account.Type == "oauth") {
				reason, until := account.blocked(now)
				groups := account.GroupIDs
				if groups == nil {
					groups = []int64{}
				}
				snapshot.Accounts = append(snapshot.Accounts, sub2APIQuotaAccount{
					ID: account.ID, Name: account.Name, Platform: account.Platform, Type: account.Type,
					Available: reason == "", Blocked: reason, BlockedTill: until,
					Concurrency: account.Concurrency, CurrentConcurrency: account.CurrentConcurrency,
					Priority: account.Priority, GroupIDs: groups,
				})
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
				account.SevenDayFable, account.SevenDaySonnet = old.SevenDayFable, old.SevenDaySonnet
				account.ReadFailed = true
				continue
			}
			account.SampledAt = usage.SampledAt
			account.FiveHour, account.SevenDay = usage.FiveHour.observed(), usage.SevenDay.observed()
			account.SevenDayFable, account.SevenDaySonnet = usage.SevenDayFable.observed(), usage.SevenDaySonnet.observed()
			account.NeedsReauth, account.Banned = usage.NeedsReauth, usage.Banned
		}
	}
	c.enrich(ctx, now, snapshot, previous, prior)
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
		go func() {
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for {
				client := newSub2APIQuotaClient(sub2APIQuotaCredential())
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
