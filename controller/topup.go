package controller

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
	"github.com/shopspring/decimal"
)

func GetTopUpInfo(c *gin.Context) {
	complianceConfirmed := operation_setting.IsPaymentComplianceConfirmed()

	// 获取支付方式
	payMethods := operation_setting.PayMethods
	if !complianceConfirmed {
		payMethods = []map[string]string{}
	}

	// CoreCode: the Stripe methods an administrator lists (stripe,
	// stripe_card, stripe_wechat_pay, stripe_alipay) show only while Stripe
	// is configured; with none listed, one "Stripe" method is appended. A
	// Stripe method whose small orders go through epay carries
	// epay_max_money, the CNY price at or below which the console sends it
	// to epay. The list and its entries are copied so the shared PayMethods
	// option is never changed.
	stripeEnabled := isStripeTopUpEnabled()
	hasStripe := false
	dodoAllowed := canUseDodoPayments(c.GetInt("role"))
	hasDodo := false
	listed := payMethods
	payMethods = make([]map[string]string, 0, len(listed)+1)
	for _, method := range listed {
		// CoreCode: a listed Dodo Payments entry names its button; it shows
		// only to whom the method is open.
		if method["type"] == model.PaymentMethodDodoPayments {
			if !dodoAllowed {
				continue
			}
			hasDodo = true
			method = dodoPaymentsWalletMethod(method)
		}
		if isStripeWalletMethod(method["type"]) {
			if !stripeEnabled {
				continue
			}
			hasStripe = true
			if epayMax := stripeSmallOrderEpayMax(method["type"]); epayMax > 0 {
				method = maps.Clone(method)
				method["epay_max_money"] = strconv.FormatFloat(epayMax, 'f', -1, 64)
			}
		}
		payMethods = append(payMethods, method)
	}
	if stripeEnabled && !hasStripe {
		payMethods = append(payMethods, map[string]string{
			"name":      "Stripe",
			"type":      "stripe",
			"color":     "#635BFF",
			"min_topup": strconv.Itoa(setting.StripeMinTopUp),
		})
	}

	// Waffo Pancake is displayed above the standard Waffo gateway.
	enableWaffoPancake := isWaffoPancakeTopUpEnabled()
	if enableWaffoPancake {
		hasWaffoPancake := false
		for _, method := range payMethods {
			if method["type"] == model.PaymentMethodWaffoPancake {
				hasWaffoPancake = true
				break
			}
		}

		if !hasWaffoPancake {
			payMethods = append(payMethods, map[string]string{
				"name":      "Waffo Pancake",
				"type":      model.PaymentMethodWaffoPancake,
				"color":     "#F97316",
				"min_topup": strconv.Itoa(setting.WaffoPancakeMinTopUp),
			})
		}
	}

	// 如果启用了 Waffo 支付，添加到支付方法列表
	enableWaffo := isWaffoTopUpEnabled()
	if enableWaffo {
		hasWaffo := false
		for _, method := range payMethods {
			if method["type"] == model.PaymentMethodWaffo {
				hasWaffo = true
				break
			}
		}

		if !hasWaffo {
			waffoMethod := map[string]string{
				"name":      "Waffo (Global Payment)",
				"type":      model.PaymentMethodWaffo,
				"color":     "#3B82F6",
				"min_topup": strconv.Itoa(setting.WaffoMinTopUp),
			}
			payMethods = append(payMethods, waffoMethod)
		}
	}

	// CoreCode addition: USDT and USDC. A user who may use on-chain deposits
	// gets their own deposit address, which replaces NOWPayments in the
	// wallet: it costs less and earns ChainDepositBonusRate more. Everyone
	// else keeps NOWPayments, one method whose network the customer picks in
	// the payment dialog. Its currencies are left out for a user with an
	// address too, so the plan dialog offers no NOWPayments either: they top
	// up on-chain and pay the plan from the balance. Its callback keeps
	// crediting invoices already open.
	enableNowPayments := isNowPaymentsTopUpEnabled()
	chainDepositAvailable := canUseChainDeposit(c.GetInt("role"))
	if chainDepositAvailable {
		payMethods = append(payMethods, map[string]string{
			"name":       "On-chain deposit (USDT/USDC)",
			"type":       model.PaymentMethodChainDeposit,
			"color":      "#26A17B",
			"min_topup":  "0",
			"bonus_rate": strconv.FormatFloat(setting.ChainDepositBonusRate, 'f', -1, 64),
		})
	} else if enableNowPayments {
		payMethods = append(payMethods, map[string]string{
			"name":      "USDT / USDC",
			"type":      model.PaymentMethodNowPayments,
			"color":     "#26A17B",
			"min_topup": strconv.Itoa(setting.NowPaymentsMinTopUp),
		})
	}

	// CoreCode addition: Dodo Payments Checkout, shown to administrators only
	// while DodoPaymentsAdminOnly is on. Its order is priced like epay's, so
	// the console quotes it through /api/user/amount. Without a listed entry,
	// one is appended.
	if dodoAllowed && !hasDodo {
		payMethods = append(payMethods, dodoPaymentsWalletMethod(map[string]string{
			"name":  "Dodo Payments",
			"type":  model.PaymentMethodDodoPayments,
			"color": "#0F172A",
		}))
	}

	// userConcurrencyInfo reads the paid total afresh; the level reads it after.
	concurrency := userConcurrencyInfo(c.GetInt("id"), c.GetString("group"))
	// With chain_deposit_amount_options set, a wallet whose only way to add
	// funds is the on-chain deposit takes an amount in the display currency,
	// and chain_deposit_bonus_tiers (ChainDepositBonusTiers) are the tiers its
	// credits are read in. Both are null while unset.
	data := gin.H{
		"chain_deposit_available":          chainDepositAvailable,
		"chain_deposit_amount_options":     setting.ChainDepositAmountOptions,
		"chain_deposit_bonus_tiers":        setting.ChainDepositBonusTiers,
		"enable_online_topup":              isEpayTopUpEnabled(),
		"enable_stripe_topup":              isStripeTopUpEnabled(),
		"enable_creem_topup":               isCreemTopUpEnabled(),
		"enable_waffo_topup":               enableWaffo,
		"enable_waffo_pancake_topup":       enableWaffoPancake,
		"enable_redemption":                complianceConfirmed,
		"payment_compliance_confirmed":     complianceConfirmed,
		"payment_compliance_terms_version": operation_setting.CurrentComplianceTermsVersion,
		"waffo_pay_methods": func() any {
			if enableWaffo {
				return setting.GetWaffoPayMethods()
			}
			return nil
		}(),
		"creem_products":          setting.CreemProducts,
		"pay_methods":             payMethods,
		"min_topup":               operation_setting.MinTopUp,
		"stripe_min_topup":        setting.StripeMinTopUp,
		"waffo_min_topup":         setting.WaffoMinTopUp,
		"waffo_pancake_min_topup": setting.WaffoPancakeMinTopUp,
		"nowpayments_currencies": func() any {
			if enableNowPayments && !chainDepositAvailable {
				return setting.GetNowPaymentsPayCurrencies()
			}
			return []setting.NowPaymentsCurrency{}
		}(),
		"amount_options": operation_setting.GetPaymentSetting().AmountOptions,
		"discount":       operation_setting.GetPaymentSetting().AmountDiscount,
		"bonus":          topUpInfoBonusTiers(c.GetInt("id")),
		"bonus_campaign": operation_setting.GetPaymentSetting().BonusCampaign,
		"topup_link":     common.TopUpLink,
		"concurrency":    concurrency,
		"user_level":     userLevelInfo(concurrency.PaidTotal),
	}
	common.ApiSuccess(c, data)
}

// dodoPaymentsWalletMethod copies a Dodo Payments wallet entry, marks it in
// test mode, and gives it the epay minimum unless it names its own.
func dodoPaymentsWalletMethod(method map[string]string) map[string]string {
	method = maps.Clone(method)
	if setting.DodoPaymentsTestMode {
		method["name"] += " (Test)"
	}
	if method["min_topup"] == "" {
		method["min_topup"] = strconv.Itoa(operation_setting.MinTopUp)
	}
	return method
}

// UserConcurrency tells a customer their concurrency limit, what they have
// paid in total, and the tiers that raise the limit, for the wallet.
type UserConcurrency struct {
	Limit      int                                 `json:"limit"`
	Source     string                              `json:"source"`
	GroupLimit int                                 `json:"group_limit"`
	PaidTotal  float64                             `json:"paid_total"`
	Tiers      []operation_setting.ConcurrencyTier `json:"tiers"`
}

// userConcurrencyInfo reads the paid total afresh, so a customer who just
// paid sees the new tier and the limiter picks it up at once.
func userConcurrencyInfo(userID int, group string) UserConcurrency {
	paid, err := model.RefreshUserPaidMoney(userID)
	if err != nil {
		paid = model.CachedUserPaidMoney(userID)
	}
	limit, source := operation_setting.EffectiveUserConcurrencyLimit(userID, group, func() float64 { return paid })
	info := UserConcurrency{
		Limit:      limit,
		Source:     source,
		GroupLimit: operation_setting.GetUserConcurrencyLimit(group),
		PaidTotal:  paid,
		Tiers:      []operation_setting.ConcurrencyTier{},
	}
	// A per-user limit or an unlimited group is not something to buy past.
	if source != operation_setting.ConcurrencySourceUser && info.GroupLimit > 0 {
		info.Tiers = operation_setting.GetTokenSetting().ConcurrencyTiers
	}
	return info
}

// UserLevelInfo tells a customer what they have paid in total and the user
// levels that paying more reaches, for the wallet. Levels is empty while no
// ladder is configured.
type UserLevelInfo struct {
	PaidTotal float64                       `json:"paid_total"`
	Levels    []operation_setting.UserLevel `json:"levels"`
}

func userLevelInfo(paid float64) UserLevelInfo {
	levels := append([]operation_setting.UserLevel{}, operation_setting.GetUserLevelSetting().Levels...)
	sort.Slice(levels, func(i, j int) bool { return levels[i].MinPaid < levels[j].MinPaid })
	return UserLevelInfo{PaidTotal: paid, Levels: levels}
}

type EpayRequest struct {
	Amount        int64  `json:"amount"`
	PaymentMethod string `json:"payment_method"`
}

type AmountRequest struct {
	Amount int64 `json:"amount"`
}

func GetEpayClient() *epay.Client {
	if operation_setting.PayAddress == "" || operation_setting.EpayId == "" {
		return nil
	}
	config := &epay.Config{
		PartnerID: operation_setting.EpayId,
		Key:       operation_setting.EpayKey,
	}
	if paymentSetting := operation_setting.GetPaymentSetting(); paymentSetting.EpaySignType == operation_setting.EpaySignTypeRSA {
		config.SignType = epay.SignTypeRSA
		config.MerchantPrivateKey = paymentSetting.EpayMerchantPrivateKey
		config.PlatformPublicKey = paymentSetting.EpayPlatformPublicKey
	} else if operation_setting.EpayKey == "" {
		return nil
	}
	withUrl, err := epay.NewClient(config, operation_setting.PayAddress)
	if err != nil {
		return nil
	}
	return withUrl
}

func epayCallbackPartnerMatches(client *epay.Client, params map[string]string) bool {
	if client == nil || client.Config == nil {
		return false
	}
	if !strings.EqualFold(client.Config.SignType, epay.SignTypeRSA) {
		return true
	}
	expectedPID := client.Config.PartnerID
	if strings.TrimSpace(expectedPID) == "" {
		return false
	}
	return params["pid"] == expectedPID
}

func getPayMoney(amount int64, group string) float64 {
	dAmount := decimal.NewFromInt(amount)
	// 充值金额以“展示类型”为准：
	// - USD/CNY: 前端传 amount 为金额单位；TOKENS: 前端传 tokens，需要换成 USD 金额
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		dQuotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		dAmount = dAmount.Div(dQuotaPerUnit)
	}

	topupGroupRatio := common.GetTopupGroupRatio(group)
	if topupGroupRatio == 0 {
		topupGroupRatio = 1
	}

	dTopupGroupRatio := decimal.NewFromFloat(topupGroupRatio)
	dPrice := decimal.NewFromFloat(operation_setting.Price)
	// apply optional preset discount by the original request amount (if configured), default 1.0
	discount := 1.0
	if ds, ok := operation_setting.GetPaymentSetting().AmountDiscount[int(amount)]; ok {
		if ds > 0 {
			discount = ds
		}
	}
	dDiscount := decimal.NewFromFloat(discount)

	payMoney := dAmount.Mul(dPrice).Mul(dTopupGroupRatio).Mul(dDiscount)

	return payMoney.InexactFloat64()
}

func getMinTopup() int64 {
	minTopup := operation_setting.MinTopUp
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		dMinTopup := decimal.NewFromInt(int64(minTopup))
		dQuotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		quota, err := common.WalletQuotaFromDecimalStrict(dMinTopup.Mul(dQuotaPerUnit))
		if err != nil {
			return common.MaxWalletQuota
		}
		minTopup = quota
	}
	return int64(minTopup)
}

func getTopUpQuota(amount int64) (int, error) {
	quota := decimal.NewFromInt(amount)
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		quotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		quota = decimal.NewFromInt(quota.Div(quotaPerUnit).IntPart()).Mul(quotaPerUnit)
	} else {
		quota = quota.Mul(decimal.NewFromFloat(common.QuotaPerUnit))
	}
	return common.WalletQuotaFromDecimalStrict(quota)
}

// topUpBonusQuota is the extra quota an online top-up of amount by the user
// earns: payment_setting.amount_bonus, or the user's contract rate where it
// is higher (model.TopUpBonusTiersFor). The order keeps it, so a tier changed
// while the customer pays does not change what they were shown.
func topUpBonusQuota(userId int, amount int64) (int, error) {
	tiers, err := model.TopUpBonusTiersFor(userId)
	if err != nil {
		common.SysError(common.LogText("failed to read the contract bonus of user %d: %s", userId, err.Error()))
		return 0, common.NewMessage("Failed to create order")
	}
	_, rate := operation_setting.BonusTierIn(tiers, amount)
	if rate <= 0 {
		return 0, nil
	}
	quota, err := getTopUpQuota(amount)
	if err != nil {
		return 0, err
	}
	return common.WalletQuotaFromDecimalStrict(decimal.NewFromInt(int64(quota)).Mul(decimal.NewFromFloat(rate)).Floor())
}

// topUpInfoBonusTiers is the bonus tiers the wallet shows the user: the
// site's, raised to the user's contract rate. Reading the contract rate fails
// to the site's tiers, which the user earns at least.
func topUpInfoBonusTiers(userId int) map[int]float64 {
	tiers, err := model.TopUpBonusTiersFor(userId)
	if err != nil {
		common.SysError(common.LogText("failed to read the contract bonus of user %d: %s", userId, err.Error()))
		return operation_setting.GetPaymentSetting().AmountBonus
	}
	return tiers
}

func getMaxTopUpAmount() int64 {
	if common.QuotaPerUnit <= 0 {
		return 0
	}
	quotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
	maxStoredAmount := decimal.NewFromInt(common.MaxWalletQuota).
		Div(quotaPerUnit).
		Floor()
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		return maxStoredAmount.Add(decimal.NewFromInt(1)).
			Mul(quotaPerUnit).
			Ceil().
			Sub(decimal.NewFromInt(1)).
			IntPart()
	}
	return maxStoredAmount.IntPart()
}

func validateCreditedQuota(quota decimal.Decimal) (int, error) {
	value, err := common.WalletQuotaFromDecimalStrict(quota)
	if err != nil {
		return 0, common.NewMessage("Top-up quota exceeds the range the system can represent")
	}
	if value <= 0 {
		return 0, common.NewMessage("Top-up quota must be greater than 0")
	}
	return value, nil
}

func validateTopUpQuota(amount int64) (int, error) {
	quota, err := getTopUpQuota(amount)
	if err == nil && quota > 0 {
		return quota, nil
	}
	maxAmount := getMaxTopUpAmount()
	if maxAmount > 0 && amount > maxAmount {
		return 0, common.NewMessage("Top-up amount cannot exceed {{max}}", map[string]any{"max": maxAmount})
	}
	return 0, common.NewMessage("Invalid top-up amount")
}

// paymentError answers payment endpoints in their {"message": "error",
// "data": text} shape. When err is or wraps a *common.Message, the response
// also carries message_key and message_params for the web console.
func paymentError(c *gin.Context, err error) {
	body := gin.H{"message": "error", "data": err.Error()}
	var message *common.Message
	if errors.As(err, &message) {
		maps.Copy(body, message.Fields())
	}
	c.JSON(http.StatusOK, body)
}

func rejectInvalidCreditedQuota(c *gin.Context, userId int, quota decimal.Decimal) bool {
	creditedQuota, err := validateCreditedQuota(quota)
	if err == nil {
		err = model.ValidateTopUpQuotaCapacity(userId, creditedQuota)
	}
	if err != nil {
		paymentError(c, err)
		return true
	}
	return false
}

func rejectInvalidTopUpQuota(c *gin.Context, userId int, amount int64) bool {
	creditedQuota, err := validateTopUpQuota(amount)
	if err == nil {
		err = model.ValidateTopUpQuotaCapacity(userId, creditedQuota)
	}
	if err != nil {
		paymentError(c, err)
		return true
	}
	return false
}

func RequestEpay(c *gin.Context) {
	var req EpayRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	if req.Amount < getMinTopup() {
		paymentError(c, common.NewMessage("Top-up amount cannot be less than {{min}}", map[string]any{"min": getMinTopup()}))
		return
	}
	id := c.GetInt("id")
	if rejectInvalidTopUpQuota(c, id, req.Amount) {
		return
	}
	bonusQuota, err := topUpBonusQuota(id, req.Amount)
	if err == nil && bonusQuota > 0 {
		quota, _ := getTopUpQuota(req.Amount)
		err = model.ValidateTopUpQuotaCapacity(id, quota+bonusQuota)
	}
	if err != nil {
		paymentError(c, err)
		return
	}

	group, err := model.GetUserGroup(id, true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}
	payMoney := getPayMoney(req.Amount, group)
	if payMoney < 0.01 {
		paymentError(c, common.NewMessage("Payment amount is too low"))
		return
	}

	// CoreCode: a small order paid by a Stripe method that has an epay twin
	// comes here under the Stripe method's name (stripeEpayTwins).
	epayType, ok := epayTypeFor(req.PaymentMethod, payMoney)
	if !ok {
		paymentError(c, common.NewMessage("Payment method does not exist"))
		return
	}

	callBackAddress := service.GetCallbackAddress()
	returnUrl, _ := url.Parse(paymentReturnPath("/usage-logs"))
	notifyUrl, _ := url.Parse(callBackAddress + "/api/user/epay/notify")
	tradeNo := fmt.Sprintf("%s%d", common.GetRandomString(6), time.Now().Unix())
	tradeNo = fmt.Sprintf("USR%dNO%s", id, tradeNo)
	client := GetEpayClient()
	if client == nil {
		paymentError(c, common.NewMessage("Payment information has not been configured by administrator"))
		return
	}
	uri, params, err := client.Purchase(&epay.PurchaseArgs{
		Type:           epayType,
		ServiceTradeNo: tradeNo,
		Name:           fmt.Sprintf("TUC%d", req.Amount),
		Money:          strconv.FormatFloat(payMoney, 'f', 2, 64),
		Device:         epay.PC,
		NotifyUrl:      notifyUrl,
		ReturnUrl:      returnUrl,
	})
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Epay failed to start payment user_id=%d trade_no=%s payment_method=%s amount=%d error=%q", id, tradeNo, epayType, req.Amount, err.Error()))
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}
	amount := req.Amount
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		dAmount := decimal.NewFromInt(int64(amount))
		dQuotaPerUnit := decimal.NewFromFloat(common.QuotaPerUnit)
		amount = dAmount.Div(dQuotaPerUnit).IntPart()
	}
	topUp := &model.TopUp{
		UserId:          id,
		Amount:          amount,
		Money:           payMoney,
		TradeNo:         tradeNo,
		PaymentMethod:   epayType,
		PaymentProvider: model.PaymentProviderEpay,
		BonusQuota:      int64(bonusQuota),
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	err = topUp.Insert()
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Epay failed to create top-up order user_id=%d trade_no=%s payment_method=%s amount=%d error=%q", id, tradeNo, epayType, req.Amount, err.Error()))
		paymentError(c, common.NewMessage("Failed to create order"))
		return
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Epay top-up order created user_id=%d trade_no=%s payment_method=%s amount=%d money=%.2f uri=%q params=%q", id, tradeNo, epayType, req.Amount, payMoney, uri, redactedPaymentParams(params)))
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": params, "url": uri, "trade_no": tradeNo})
}

// tradeNo lock
var orderLocks sync.Map
var createLock sync.Mutex

// refCountedMutex 带引用计数的互斥锁，确保最后一个使用者才从 map 中删除
type refCountedMutex struct {
	mu       sync.Mutex
	refCount int
}

// LockOrder 尝试对给定订单号加锁
func LockOrder(tradeNo string) {
	createLock.Lock()
	var rcm *refCountedMutex
	if v, ok := orderLocks.Load(tradeNo); ok {
		rcm = v.(*refCountedMutex)
	} else {
		rcm = &refCountedMutex{}
		orderLocks.Store(tradeNo, rcm)
	}
	rcm.refCount++
	createLock.Unlock()
	rcm.mu.Lock()
}

// UnlockOrder 释放给定订单号的锁
func UnlockOrder(tradeNo string) {
	v, ok := orderLocks.Load(tradeNo)
	if !ok {
		return
	}
	rcm := v.(*refCountedMutex)
	rcm.mu.Unlock()

	createLock.Lock()
	rcm.refCount--
	if rcm.refCount == 0 {
		orderLocks.Delete(tradeNo)
	}
	createLock.Unlock()
}

func EpayNotify(c *gin.Context) {
	if !isEpayWebhookEnabled() {
		logger.LogWarn(c.Request.Context(), common.LogText("Epay webhook rejected reason=webhook_disabled path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}

	var params map[string]string

	if c.Request.Method == "POST" {
		// POST 请求：从 POST body 解析参数
		if err := c.Request.ParseForm(); err != nil {
			logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to parse POST form path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
			_, _ = c.Writer.Write([]byte("fail"))
			return
		}
		params = lo.Reduce(lo.Keys(c.Request.PostForm), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.PostForm.Get(t)
			return r
		}, map[string]string{})
	} else {
		// GET 请求：从 URL Query 解析参数
		params = lo.Reduce(lo.Keys(c.Request.URL.Query()), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.URL.Query().Get(t)
			return r
		}, map[string]string{})
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Epay webhook received request path=%q client_ip=%s method=%s params=%q", c.Request.RequestURI, c.ClientIP(), c.Request.Method, redactedPaymentParams(params)))

	if len(params) == 0 {
		logger.LogWarn(c.Request.Context(), common.LogText("Epay webhook params are empty path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}
	client := GetEpayClient()
	if client == nil {
		logger.LogError(c.Request.Context(), common.LogText("Epay client is not initialized path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		_, err := c.Writer.Write([]byte("fail"))
		if err != nil {
			logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to write response path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
		}
		return
	}
	verifyInfo, err := client.Verify(params)
	if err != nil || !verifyInfo.VerifyStatus {
		if _, writeErr := c.Writer.Write([]byte("fail")); writeErr != nil {
			logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to write response path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), writeErr.Error()))
		}
		if err != nil {
			logger.LogWarn(c.Request.Context(), common.LogText("Epay webhook signature verification failed path=%q client_ip=%s verify_error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
		} else {
			logger.LogWarn(c.Request.Context(), common.LogText("Epay webhook signature verification failed path=%q client_ip=%s verify_status=false", c.Request.RequestURI, c.ClientIP()))
		}
		return
	}
	if !epayCallbackPartnerMatches(client, params) {
		if _, writeErr := c.Writer.Write([]byte("fail")); writeErr != nil {
			logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to write response path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), writeErr.Error()))
		}
		logger.LogWarn(c.Request.Context(), common.LogText("Epay webhook partner id mismatch path=%q client_ip=%s callback_pid=%q", c.Request.URL.Path, c.ClientIP(), params["pid"]))
		return
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Epay webhook signature verified trade_no=%s callback_type=%s trade_status=%s client_ip=%s verify_info=%q", verifyInfo.ServiceTradeNo, verifyInfo.Type, verifyInfo.TradeStatus, c.ClientIP(), common.GetJsonString(verifyInfo)))

	if verifyInfo.TradeStatus == epay.StatusTradeSuccess {
		// 进程内锁只是优化；重复/并发回调的正确性由 RechargeEpay 的
		// 数据库行锁 + 事务内状态校验保证（多实例部署下同样安全）。
		LockOrder(verifyInfo.ServiceTradeNo)
		defer UnlockOrder(verifyInfo.ServiceTradeNo)
		alreadyDone, err := model.RechargeEpay(verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP())
		if err != nil {
			switch {
			case errors.Is(err, model.ErrTopUpNotFound):
				logger.LogWarn(c.Request.Context(), common.LogText("Epay callback order not found trade_no=%s callback_type=%s client_ip=%s verify_info=%q", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP(), common.GetJsonString(verifyInfo)))
			case errors.Is(err, model.ErrPaymentMethodMismatch):
				logger.LogWarn(c.Request.Context(), common.LogText("Epay order payment gateway mismatch trade_no=%s callback_type=%s client_ip=%s", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP()))
			case errors.Is(err, model.ErrTopUpStatusInvalid):
				logger.LogWarn(c.Request.Context(), common.LogText("Epay order status invalid trade_no=%s callback_type=%s client_ip=%s", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP()))
			default:
				logger.LogError(c.Request.Context(), common.LogText("Epay top-up processing failed trade_no=%s client_ip=%s error=%q", verifyInfo.ServiceTradeNo, c.ClientIP(), err.Error()))
			}
			if _, writeErr := c.Writer.Write([]byte("fail")); writeErr != nil {
				logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to write response trade_no=%s client_ip=%s error=%q", verifyInfo.ServiceTradeNo, c.ClientIP(), writeErr.Error()))
			}
			return
		}
		if alreadyDone {
			logger.LogInfo(c.Request.Context(), common.LogText("Epay duplicate callback ignored trade_no=%s callback_type=%s client_ip=%s", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP()))
		} else {
			logger.LogInfo(c.Request.Context(), common.LogText("Epay top-up succeeded trade_no=%s callback_type=%s client_ip=%s", verifyInfo.ServiceTradeNo, verifyInfo.Type, c.ClientIP()))
		}
	} else {
		logger.LogInfo(c.Request.Context(), common.LogText("Epay webhook ignored event trade_no=%s callback_type=%s trade_status=%s client_ip=%s verify_info=%q", verifyInfo.ServiceTradeNo, verifyInfo.Type, verifyInfo.TradeStatus, c.ClientIP(), common.GetJsonString(verifyInfo)))
	}
	if _, writeErr := c.Writer.Write([]byte("success")); writeErr != nil {
		logger.LogError(c.Request.Context(), common.LogText("Epay webhook failed to write response trade_no=%s client_ip=%s error=%q", verifyInfo.ServiceTradeNo, c.ClientIP(), writeErr.Error()))
	}
}

func RequestAmount(c *gin.Context) {
	var req AmountRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}

	if req.Amount < getMinTopup() {
		paymentError(c, common.NewMessage("Top-up amount cannot be less than {{min}}", map[string]any{"min": getMinTopup()}))
		return
	}
	id := c.GetInt("id")
	if rejectInvalidTopUpQuota(c, id, req.Amount) {
		return
	}
	group, err := model.GetUserGroup(id, true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return
	}
	payMoney := getPayMoney(req.Amount, group)
	if payMoney <= 0.01 {
		paymentError(c, common.NewMessage("Payment amount is too low"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": strconv.FormatFloat(payMoney, 'f', 2, 64)})
}

func GetUserTopUps(c *gin.Context) {
	userId := c.GetInt("id")
	pageInfo := common.GetPageQuery(c)
	keyword := c.Query("keyword")

	var (
		topups []*model.TopUp
		total  int64
		err    error
	)
	if keyword != "" {
		topups, total, err = model.SearchUserTopUps(userId, keyword, pageInfo)
	} else {
		topups, total, err = model.GetUserTopUps(userId, pageInfo)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}

	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(topups)
	common.ApiSuccess(c, pageInfo)
}

// PaymentOrderStatus is what the wallet reads to confirm one order it opened.
type PaymentOrderStatus struct {
	TradeNo string `json:"trade_no"`
	// Kind is "topup" or "subscription".
	Kind   string `json:"kind"`
	Status string `json:"status"`
	// CreditedQuota is the quota a settled top-up added; 0 while it is open, and
	// for a subscription.
	CreditedQuota int `json:"credited_quota"`
}

// GetUserPaymentOrder reports the status of one of the caller's own orders by
// trade number. Other users' orders and unknown numbers both return 404.
func GetUserPaymentOrder(c *gin.Context) {
	userId := c.GetInt("id")
	tradeNo := strings.TrimSpace(c.Query("trade_no"))
	if tradeNo == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	if order := model.GetUserSubscriptionOrderByTradeNo(userId, tradeNo); order != nil {
		common.ApiSuccess(c, PaymentOrderStatus{TradeNo: tradeNo, Kind: "subscription", Status: order.Status})
		return
	}
	topUp := model.GetUserTopUpByTradeNo(userId, tradeNo)
	if topUp == nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "order not found"})
		return
	}
	// Only a settled order has credited anything; a pending one reports 0.
	credited := 0
	if topUp.Status == common.TopUpStatusSuccess {
		var err error
		if credited, err = topUp.CreditedQuota(); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	common.ApiSuccess(c, PaymentOrderStatus{TradeNo: tradeNo, Kind: "topup", Status: topUp.Status, CreditedQuota: credited})
}

// GetAllTopUps 管理员获取全平台充值记录
func GetAllTopUps(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	keyword := c.Query("keyword")

	var (
		topups []*model.TopUp
		total  int64
		err    error
	)
	if keyword != "" {
		topups, total, err = model.SearchAllTopUps(keyword, pageInfo)
	} else {
		topups, total, err = model.GetAllTopUps(pageInfo)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}

	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(topups)
	common.ApiSuccess(c, pageInfo)
}

type AdminCompleteTopupRequest struct {
	TradeNo string `json:"trade_no"`
}

// AdminCompleteTopUp 管理员补单接口
func AdminCompleteTopUp(c *gin.Context) {
	var req AdminCompleteTopupRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.TradeNo == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	// 订单级互斥，防止并发补单
	LockOrder(req.TradeNo)
	defer UnlockOrder(req.TradeNo)

	if err := model.ManualCompleteTopUp(req.TradeNo, c.ClientIP()); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
