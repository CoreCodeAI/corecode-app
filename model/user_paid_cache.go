package model

import (
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// userPaidCacheTTL bounds how stale the concurrency tier of a user who just
// paid can be. Opening the wallet reads the total afresh and refreshes it.
const userPaidCacheTTL = 5 * time.Minute

type userPaidEntry struct {
	paid      float64
	fetchedAt time.Time
}

var userPaidCache = struct {
	sync.Mutex
	entries map[int]userPaidEntry
}{entries: map[int]userPaidEntry{}}

// CachedUserPaidMoney returns what a user paid through payment gateways,
// read at most userPaidCacheTTL ago. The per-user concurrency limit asks on
// every relay request. A failed read keeps the last value, or 0.
func CachedUserPaidMoney(userID int) float64 {
	userPaidCache.Lock()
	entry, ok := userPaidCache.entries[userID]
	userPaidCache.Unlock()
	if ok && time.Since(entry.fetchedAt) < userPaidCacheTTL {
		return entry.paid
	}
	paid, err := RefreshUserPaidMoney(userID)
	if err != nil {
		common.SysError(common.LogText("failed to read paid total of user %d: %s", userID, err.Error()))
		return entry.paid
	}
	return paid
}

// RefreshUserPaidMoney reads a user's paid total from the database and
// caches it.
func RefreshUserPaidMoney(userID int) (float64, error) {
	paid, err := AffiliatePaidMoney(DB, userID)
	if err != nil {
		return 0, err
	}
	userPaidCache.Lock()
	userPaidCache.entries[userID] = userPaidEntry{paid: paid, fetchedAt: time.Now()}
	userPaidCache.Unlock()
	return paid, nil
}

// CachedUserLevel returns the user level a user's paid total reaches, with the
// total read as CachedUserPaidMoney reads it. Without a configured ladder it
// reads nothing and reports no level.
func CachedUserLevel(userID int) (operation_setting.UserLevel, bool) {
	if userID <= 0 || !operation_setting.UserLevelsEnabled() {
		return operation_setting.UserLevel{}, false
	}
	return operation_setting.UserLevelFor(CachedUserPaidMoney(userID))
}

// UserLevelRatio is the multiplier a user's level puts on the group ratio:
// the level's ratio, or 1 below the first level.
func UserLevelRatio(userID int) (float64, string) {
	level, ok := CachedUserLevel(userID)
	if !ok {
		return 1, ""
	}
	return level.Ratio, level.Name
}
