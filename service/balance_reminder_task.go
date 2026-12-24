package service

import (
	"context"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"

	"github.com/bytedance/gopkg/util/gopool"
)

const (
	balanceReminderTickInterval = 5 * time.Minute
	balanceReminderBatchSize    = 500
	// balanceReminderMinDailyUSD is the daily spend from which a customer is
	// reminded by time left. Below it the fixed threshold is enough.
	balanceReminderMinDailyUSD = 20
	balanceReminderLowHours    = 24
	balanceReminderUrgentHours = 3
	// balanceReminderRepeatS is the least time between two notices of one level.
	balanceReminderRepeatS = 24 * 3600
)

// Levels of model.BalanceReminder.
const (
	balanceLevelFine = iota
	balanceLevelLow
	balanceLevelUrgent
)

var (
	balanceReminderOnce    sync.Once
	balanceReminderRunning atomic.Bool
)

// StartBalanceReminderTask reminds heavy customers, every five minutes on the
// master node, when their balance will last less than a day and again under
// three hours. Each notice is claimed in the database, so the two servers of a
// release can both run it.
func StartBalanceReminderTask() {
	balanceReminderOnce.Do(func() {
		if !common.IsMasterNode {
			return
		}
		gopool.Go(func() {
			ticker := time.NewTicker(balanceReminderTickInterval)
			defer ticker.Stop()
			for {
				RunBalanceRemindersOnce(time.Now().Unix())
				<-ticker.C
			}
		})
	})
}

// balanceDailyRate is the larger of the last day's spend and the week's daily
// average: a burst counts at once, and a quiet day does not hide the usual use.
func balanceDailyRate(spend model.WalletSpend) float64 {
	return max(float64(spend.Day), float64(spend.Week)/7)
}

func balanceLevel(hoursLeft float64) int {
	switch {
	case hoursLeft < balanceReminderUrgentHours:
		return balanceLevelUrgent
	case hoursLeft < balanceReminderLowHours:
		return balanceLevelLow
	default:
		return balanceLevelFine
	}
}

// RunBalanceRemindersOnce makes one pass at now (Unix seconds).
func RunBalanceRemindersOnce(now int64) {
	if !common.QuotaRemindEnabled || !balanceReminderRunning.CompareAndSwap(false, true) {
		return
	}
	defer balanceReminderRunning.Store(false)

	ctx := context.Background()
	hour := now - now%3600
	spends, err := model.RecentWalletSpend(hour-7*24*3600, hour-24*3600)
	if err != nil {
		logger.LogWarn(ctx, common.LogText("balance reminder: spend query failed: %v", err))
		return
	}
	heavy := make(map[int]model.WalletSpend)
	ids := make([]int, 0)
	for _, spend := range spends {
		if balanceDailyRate(spend) >= balanceReminderMinDailyUSD*common.QuotaPerUnit {
			heavy[spend.UserId] = spend
			ids = append(ids, spend.UserId)
		}
	}
	sent := 0
	for start := 0; start < len(ids); start += balanceReminderBatchSize {
		batch := ids[start:min(start+balanceReminderBatchSize, len(ids))]
		users, err := model.BalanceReminderUsers(batch)
		if err != nil {
			logger.LogWarn(ctx, common.LogText("balance reminder: user query failed: %v", err))
			return
		}
		stored, err := model.BalanceReminders(batch)
		if err != nil {
			logger.LogWarn(ctx, common.LogText("balance reminder: state query failed: %v", err))
			return
		}
		for _, user := range users {
			row, known := stored[user.Id]
			reminded, err := remindOfBalance(user, heavy[user.Id], row, known, now)
			if err != nil {
				logger.LogWarn(ctx, common.LogText("balance reminder failed for user %d: %v", user.Id, err))
			}
			if reminded {
				sent++
			}
		}
	}
	if sent > 0 {
		logger.LogInfo(ctx, common.LogText("balance reminders sent: %d", sent))
	}
}

// remindOfBalance moves one customer to the level the balance is at and sends
// the notice when the level rose. The first look only stores the level, so
// turning the task on mails nobody who was already low.
func remindOfBalance(user model.User, spend model.WalletSpend, row model.BalanceReminder, known bool, now int64) (bool, error) {
	setting := user.GetSetting()
	// An own threshold is the customer's choice of when to hear; checkAndSendQuotaNotify serves it.
	if (setting.QuotaWarningEnabled != nil && !*setting.QuotaWarningEnabled) || setting.QuotaWarningThreshold != 0 {
		return false, nil
	}
	rate := balanceDailyRate(spend)
	hoursLeft := float64(user.Quota) / rate * 24
	level := balanceLevel(hoursLeft)
	if !known {
		return false, model.StartBalanceReminder(user.Id, level)
	}
	if level == row.Level {
		return false, nil
	}
	next := row
	next.Level = level
	if level < row.Level {
		_, err := model.ClaimBalanceReminder(row, next)
		return false, err
	}
	// A spent balance is already refusing requests, and an idle one is not running down.
	if user.Quota <= 0 || spend.Day <= 0 {
		return false, nil
	}
	lastSent := &next.LowSentAt
	if level == balanceLevelUrgent {
		lastSent = &next.UrgentSentAt
	}
	due := now-*lastSent >= balanceReminderRepeatS
	if due {
		*lastSent = now
	}
	claimed, err := model.ClaimBalanceReminder(row, next)
	if err != nil || !claimed || !due {
		return false, err
	}
	if err := sendBalanceReminder(user, setting, hoursLeft, rate); err != nil {
		// Give the claim back so the next pass tries again.
		if _, releaseErr := model.ClaimBalanceReminder(next, row); releaseErr != nil {
			logger.LogWarn(context.Background(), common.LogText("balance reminder release failed for user %d: %v", user.Id, releaseErr))
		}
		return false, err
	}
	return true, nil
}

func sendBalanceReminder(user model.User, setting dto.UserSetting, hoursLeft float64, rate float64) error {
	lang := setting.Language
	if lang == "" {
		lang = setting.LanguageHint
	}
	data := map[string]any{
		"Hours": max(1, int(math.Round(hoursLeft))),
		"Quota": logger.FormatQuotaBrief(user.Quota),
		"Daily": logger.FormatQuotaBrief(int(rate)),
		"Link":  PaymentReturnURL("/wallet"),
	}
	title := i18n.Translate(lang, i18n.MsgNotifyBalanceHoursTitle, data)
	key := i18n.MsgNotifyBalanceHoursEmail
	if setting.NotifyType == dto.NotifyTypeBark || setting.NotifyType == dto.NotifyTypeGotify {
		key = i18n.MsgNotifyBalanceHoursPlain
	}
	return NotifyUser(user.Id, user.Email, setting, dto.NewNotify(dto.NotifyTypeQuotaExceed, title, i18n.Translate(lang, key, data), nil))
}
