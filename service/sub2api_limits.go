package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const sub2APILimitsTimeout = 10 * time.Second

// Sub2APIWindowLimit is the range of used quota, in percent, that Sub2API draws
// an account's limit from. Equal bounds fix the limit; 100 turns it off.
type Sub2APIWindowLimit struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

func (l *Sub2APIWindowLimit) valid() bool {
	return l == nil || (l.Min >= 1 && l.Min <= l.Max && l.Max <= 100)
}

// Sub2APIWindowLimits holds one limit per usage window; nil inherits.
type Sub2APIWindowLimits struct {
	FiveHour *Sub2APIWindowLimit `json:"5h"`
	SevenDay *Sub2APIWindowLimit `json:"7d"`
}

func (l Sub2APIWindowLimits) Valid() bool {
	return l.FiveHour.valid() && l.SevenDay.valid()
}

// sub2APIEffectiveLimit is the limit in force for one window. Percent is nil
// while the account has no open window to draw for.
type sub2APIEffectiveLimit struct {
	Sub2APIWindowLimit
	Percent *int   `json:"percent"`
	Source  string `json:"source"`
}

type Sub2APILimitsView struct {
	Platforms []sub2APIPlatformLimits `json:"platforms"`
	Accounts  []sub2APIAccountLimits  `json:"accounts"`
}

type sub2APIPlatformLimits struct {
	Platform string              `json:"platform"`
	Limits   Sub2APIWindowLimits `json:"limits"`
	// FallbackPercent applies to a window without a limit of its own.
	FallbackPercent int `json:"fallback_percent"`
}

type sub2APIAccountLimits struct {
	ID        int64               `json:"id"`
	Platform  string              `json:"platform"`
	Limits    Sub2APIWindowLimits `json:"limits"`
	Effective struct {
		FiveHour *sub2APIEffectiveLimit `json:"5h"`
		SevenDay *sub2APIEffectiveLimit `json:"7d"`
	} `json:"effective"`
}

// limits calls one window limit route. Sub2API answers a read and a write alike
// with every limit now in force. The errors are messages for the console.
func (c sub2APIQuotaClient) limits(ctx context.Context, method, path string, change any) (*Sub2APILimitsView, error) {
	ctx, cancel := context.WithTimeout(ctx, sub2APILimitsTimeout)
	defer cancel()
	var body []byte
	if change != nil {
		var err error
		if body, err = common.Marshal(change); err != nil {
			return nil, err
		}
	}
	view := &Sub2APILimitsView{}
	err := c.call(ctx, method, path, body, view)
	if err == nil {
		return view, nil
	}
	common.SysError("Sub2API limits request failed: " + err.Error())
	var status sub2APIStatusError
	if !errors.As(err, &status) {
		return nil, common.NewMessage("Sub2API did not answer. Check the limits again before retrying.")
	}
	switch {
	case status == http.StatusForbidden && method != http.MethodGet:
		return nil, common.NewMessage("The Sub2API key cannot change limits. Grant it accounts.window_limits.write and accounts.window_limits.defaults.write in Sub2API.")
	case status == http.StatusNotFound && method != http.MethodGet:
		return nil, common.NewMessage("Sub2API has no such account, or the key cannot change it.")
	case status == http.StatusNotFound:
		return nil, common.NewMessage("This Sub2API version cannot set limits yet.")
	default:
		return nil, common.NewMessage("Sub2API refused the request (HTTP {{status}}).", map[string]any{"status": int(status)})
	}
}

func sub2APILimits(ctx context.Context, method, path string, change any) (*Sub2APILimitsView, error) {
	client := newSub2APIQuotaClient(sub2APIQuotaCredential())
	if !strings.HasPrefix(client.key, "adm_sc_") {
		return nil, common.NewMessage("Sub2API is not configured.")
	}
	view, err := client.limits(ctx, method, path, change)
	if err == nil && change != nil && common.RedisEnabled && common.RDB != nil {
		// A new limit can pause or resume accounts: collect at the next tick
		// instead of when the five-minute claim runs out.
		common.RDB.Del(ctx, sub2APIQuotaKey+":claim")
	}
	return view, err
}

// ReadSub2APILimits reads the limits from Sub2API, which owns and applies them.
func ReadSub2APILimits(ctx context.Context) (*Sub2APILimitsView, error) {
	return sub2APILimits(ctx, http.MethodGet, "/accounts/window-limits", nil)
}

// SetSub2APIPlatformLimits replaces the limits every account of a platform
// follows unless it has its own.
func SetSub2APIPlatformLimits(ctx context.Context, platform string, limits Sub2APIWindowLimits) (*Sub2APILimitsView, error) {
	return sub2APILimits(ctx, http.MethodPut, "/accounts/window-limits", map[string]any{"platform": platform, "limits": limits})
}

// SetSub2APIAccountLimits replaces one account's own limits.
func SetSub2APIAccountLimits(ctx context.Context, accountID int64, limits Sub2APIWindowLimits) (*Sub2APILimitsView, error) {
	return sub2APILimits(ctx, http.MethodPut, fmt.Sprintf("/accounts/%d/window-limits", accountID), map[string]any{"limits": limits})
}
