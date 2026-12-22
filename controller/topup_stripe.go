package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stripe/stripe-go/v81"
	"github.com/stripe/stripe-go/v81/checkout/session"
	"github.com/stripe/stripe-go/v81/webhook"
	"github.com/thanhpk/randstr"
)

var stripeAdaptor = &StripeAdaptor{}

// StripePayRequest represents a payment request for Stripe checkout.
type StripePayRequest struct {
	// Amount is the quantity of units to purchase.
	Amount int64 `json:"amount"`
	// PaymentMethod is the wallet method: "stripe", or one limited to a single
	// Stripe payment method (see stripeWalletMethods).
	PaymentMethod string `json:"payment_method"`
	// SuccessURL is the optional custom URL to redirect after successful payment.
	// If empty, defaults to the server's console log page.
	SuccessURL string `json:"success_url,omitempty"`
	// CancelURL is the optional custom URL to redirect when payment is canceled.
	// If empty, defaults to the server's console topup page.
	CancelURL string `json:"cancel_url,omitempty"`
}

type StripeAdaptor struct {
}

// CoreCode change: a Stripe top-up is priced like an epay order. The order
// records Amount, the CNY price getPayMoney gives (Price, top-up group ratio,
// amount_discount) as Money, and the bonus fixed at order time; Checkout
// charges that price in HKD as one line item (stripe_fx.go). Upstream priced
// it from StripePriceId and StripeUnitPrice and paid no bonus, which left
// Money in a unit the top-up report, paid-total tiers and invite commission
// do not read.

// stripeWalletMethods maps each wallet method that pays through Stripe to the
// Stripe payment method types its Checkout offers. Plain "stripe" sets none,
// so Checkout offers every method the Stripe dashboard enables for the
// currency and amount.
var stripeWalletMethods = map[string][]string{
	model.PaymentMethodStripe:          nil,
	model.PaymentMethodStripeCard:      {"card"},
	model.PaymentMethodStripeWeChatPay: {"wechat_pay"},
	model.PaymentMethodStripeAlipay:    {"alipay"},
}

func isStripeWalletMethod(method string) bool {
	_, ok := stripeWalletMethods[method]
	return ok
}

// stripeMaxTopUp caps one Stripe order, as upstream does, to bound what a
// stolen card can buy in one checkout.
const stripeMaxTopUp = 10000

// stripeEpayTwins maps a Stripe wallet method to the epay type that takes
// its orders priced at or below StripeSmallOrderEpayMax. Cards have no twin.
var stripeEpayTwins = map[string]string{
	model.PaymentMethodStripeWeChatPay: "wxpay",
	model.PaymentMethodStripeAlipay:    "alipay",
}

// stripeSmallOrderEpayMax is the CNY price at or below which a listed Stripe
// method with an epay twin pays through epay, or zero when none does: the
// setting is off, or epay is not configured.
func stripeSmallOrderEpayMax(method string) float64 {
	if _, ok := stripeEpayTwins[method]; !ok || !isEpayTopUpEnabled() {
		return 0
	}
	return max(setting.StripeSmallOrderEpayMax, 0)
}

// epayTypeFor returns the epay type that charges an order of payMoney paid
// by a listed wallet method: the method itself for an epay method, or the
// epay twin of a Stripe method when the order is small enough.
func epayTypeFor(method string, payMoney float64) (string, bool) {
	if !operation_setting.ContainsPayMethod(method) {
		return "", false
	}
	if !isStripeWalletMethod(method) {
		return method, true
	}
	if payMoney > stripeSmallOrderEpayMax(method) {
		return "", false
	}
	return stripeEpayTwins[method], true
}

// stripeQuote validates a top-up amount and returns its CNY price. It answers
// the client itself and returns ok=false when the amount is refused.
func stripeQuote(c *gin.Context, amount int64) (payMoney float64, ok bool) {
	if !isStripeTopUpEnabled() {
		paymentError(c, common.NewMessage("Payment information has not been configured by administrator"))
		return 0, false
	}
	if amount < getStripeMinTopup() {
		paymentError(c, common.NewMessage("Top-up amount cannot be less than {{min}}", map[string]any{"min": getStripeMinTopup()}))
		return 0, false
	}
	if amount > stripeMaxTopUp {
		paymentError(c, common.NewMessage("Top-up amount cannot exceed {{max}}", map[string]any{"max": stripeMaxTopUp}))
		return 0, false
	}
	id := c.GetInt("id")
	if rejectInvalidTopUpQuota(c, id, amount) {
		return 0, false
	}
	group, err := model.GetUserGroup(id, true)
	if err != nil {
		paymentError(c, common.NewMessage("Failed to get the user group"))
		return 0, false
	}
	payMoney = getPayMoney(amount, group)
	if payMoney < 0.01 {
		paymentError(c, common.NewMessage("Payment amount is too low"))
		return 0, false
	}
	return payMoney, true
}

func (*StripeAdaptor) RequestAmount(c *gin.Context, req *StripePayRequest) {
	payMoney, ok := stripeQuote(c, req.Amount)
	if !ok {
		return
	}
	resp := gin.H{"message": "success", "data": strconv.FormatFloat(payMoney, 'f', 2, 64)}
	// hkd_amount is what Checkout will charge, so the console can show the
	// HKD figure before the customer sees it on Stripe's page. It is left out
	// when no rate is available: the quote itself never depends on the rate,
	// and an order the console sends to epay is not charged in HKD at all.
	if rate, err := stripeHKDPerCNY(c.Request.Context()); err == nil {
		resp["hkd_amount"] = decimal.NewFromInt(stripeHKDCents(payMoney, rate)).Div(decimal.NewFromInt(100)).StringFixed(2)
	}
	c.JSON(http.StatusOK, resp)
}

func (*StripeAdaptor) RequestPay(c *gin.Context, req *StripePayRequest) {
	if !isStripeWalletMethod(req.PaymentMethod) {
		paymentError(c, common.NewMessage("Unsupported payment channel"))
		return
	}
	if req.SuccessURL != "" && common.ValidateRedirectURL(req.SuccessURL) != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Payment success redirect URL is not in the trusted domain list"), gin.H{"data": ""})
		return
	}
	if req.CancelURL != "" && common.ValidateRedirectURL(req.CancelURL) != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Payment cancel redirect URL is not in the trusted domain list"), gin.H{"data": ""})
		return
	}
	payMoney, ok := stripeQuote(c, req.Amount)
	if !ok {
		return
	}

	id := c.GetInt("id")
	user, err := model.GetUserById(id, false)
	if err != nil || user == nil {
		paymentError(c, common.NewMessage("User does not exist"))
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

	rate, err := stripeHKDPerCNY(c.Request.Context())
	if err != nil {
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}
	hkdCents := stripeHKDCents(payMoney, rate)

	reference := fmt.Sprintf("new-api-ref-%d-%d-%s", user.Id, time.Now().UnixMilli(), randstr.String(4))
	referenceId := "ref_" + common.Sha1([]byte(reference))

	payLink, err := genStripeLink(stripeCheckoutParams(referenceId, user.StripeCustomer, user.Email, payMoney, hkdCents,
		system_setting.SiteName()+" 余额充值", stripeWalletMethods[req.PaymentMethod], req.SuccessURL, req.CancelURL))
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Stripe failed to create Checkout Session user_id=%d trade_no=%s amount=%d error=%q", id, referenceId, req.Amount, err.Error()))
		paymentError(c, common.NewMessage("Failed to start payment"))
		return
	}

	amount := req.Amount
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		amount = decimal.NewFromInt(amount).Div(decimal.NewFromFloat(common.QuotaPerUnit)).IntPart()
	}
	topUp := &model.TopUp{
		UserId:          id,
		Amount:          amount,
		Money:           payMoney,
		TradeNo:         referenceId,
		PaymentMethod:   req.PaymentMethod,
		PaymentProvider: model.PaymentProviderStripe,
		BonusQuota:      int64(bonusQuota),
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	err = topUp.Insert()
	if err != nil {
		logger.LogError(c.Request.Context(), common.LogText("Stripe failed to create top-up order user_id=%d trade_no=%s amount=%d error=%q", id, referenceId, req.Amount, err.Error()))
		paymentError(c, common.NewMessage("Failed to create order"))
		return
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Stripe top-up order created user_id=%d trade_no=%s amount=%d money=%.2f hkd_cents=%d hkd_per_cny=%s", id, referenceId, req.Amount, payMoney, hkdCents, rate.String()))
	c.JSON(http.StatusOK, gin.H{
		"message": "success",
		"data": gin.H{
			"pay_link": payLink,
			"trade_no": referenceId,
		},
	})
}

func RequestStripeAmount(c *gin.Context) {
	var req StripePayRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	stripeAdaptor.RequestAmount(c, &req)
}

func RequestStripePay(c *gin.Context) {
	var req StripePayRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		paymentError(c, common.NewMessage("Invalid parameters"))
		return
	}
	stripeAdaptor.RequestPay(c, &req)
}

func StripeWebhook(c *gin.Context) {
	ctx := c.Request.Context()
	if !isStripeWebhookEnabled() {
		logger.LogWarn(ctx, common.LogText("Stripe webhook rejected reason=webhook_disabled path=%q client_ip=%s", c.Request.RequestURI, c.ClientIP()))
		c.AbortWithStatus(http.StatusForbidden)
		return
	}

	payload, err := io.ReadAll(c.Request.Body)
	if err != nil {
		logger.LogError(ctx, common.LogText("Stripe webhook failed to read request body path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
		c.AbortWithStatus(http.StatusServiceUnavailable)
		return
	}

	signature := c.GetHeader("Stripe-Signature")
	logger.LogInfo(ctx, common.LogText("Stripe webhook received request path=%q client_ip=%s signature_present=%t body=%s", c.Request.RequestURI, c.ClientIP(), signaturePresent(signature), payloadFingerprint(payload)))
	event, err := webhook.ConstructEventWithOptions(payload, signature, setting.StripeWebhookSecret, webhook.ConstructEventOptions{
		IgnoreAPIVersionMismatch: true,
	})

	if err != nil {
		logger.LogWarn(ctx, common.LogText("Stripe webhook signature verification failed path=%q client_ip=%s error=%q", c.Request.RequestURI, c.ClientIP(), err.Error()))
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	callerIp := c.ClientIP()
	logger.LogInfo(ctx, common.LogText("Stripe webhook signature verified event_type=%s client_ip=%s path=%q", string(event.Type), callerIp, c.Request.RequestURI))
	switch event.Type {
	case stripe.EventTypeCheckoutSessionCompleted:
		sessionCompleted(ctx, event, callerIp)
	case stripe.EventTypeCheckoutSessionExpired:
		sessionExpired(ctx, event)
	case stripe.EventTypeCheckoutSessionAsyncPaymentSucceeded:
		sessionAsyncPaymentSucceeded(ctx, event, callerIp)
	case stripe.EventTypeCheckoutSessionAsyncPaymentFailed:
		sessionAsyncPaymentFailed(ctx, event, callerIp)
	case stripe.EventTypeChargeRefunded:
		chargeRefunded(ctx, event, callerIp)
	default:
		logger.LogInfo(ctx, common.LogText("Stripe webhook ignored event event_type=%s client_ip=%s", string(event.Type), callerIp))
	}

	c.Status(http.StatusOK)
}

// stripeTradeNoKey is the Checkout Session metadata key holding the order
// number. Only our API key can write a session's metadata.
const stripeTradeNoKey = "trade_no"

// stripeUnboundSessionsUntil ends the acceptance of sessions without the
// metadata, for orders opened before it was written: 2026-12-24 00:00 UTC.
const stripeUnboundSessionsUntil = 1798070400

// stripeSessionTradeNo returns the order a Checkout Session pays for, or ""
// when nothing proves this server opened the session. Stripe's signature does
// not prove it: whoever pays through a Payment Link or a pricing table sets
// client_reference_id in the URL, and could name a larger order than they pay.
func stripeSessionTradeNo(reference string, metadata string, created int64, paymentLink bool) string {
	if metadata != "" {
		if metadata == reference {
			return reference
		}
		return ""
	}
	if paymentLink || created <= 0 || created >= stripeUnboundSessionsUntil {
		return ""
	}
	return reference
}

func stripeEventTradeNo(ctx context.Context, event stripe.Event) string {
	object := event.Data.Object
	metadata, _ := object["metadata"].(map[string]any)
	bound, _ := metadata[stripeTradeNoKey].(string)
	created, _ := object["created"].(float64)
	reference := event.GetObjectValue("client_reference_id")
	tradeNo := stripeSessionTradeNo(reference, bound, int64(created), object["payment_link"] != nil)
	if tradeNo == "" && reference != "" {
		logger.LogError(ctx, common.LogText("Stripe session was not opened by this server, order left untouched session=%s client_reference_id=%q event_type=%s", event.GetObjectValue("id"), reference, string(event.Type)))
	}
	return tradeNo
}

func sessionCompleted(ctx context.Context, event stripe.Event, callerIp string) {
	customerId := event.GetObjectValue("customer")
	referenceId := stripeEventTradeNo(ctx, event)
	status := event.GetObjectValue("status")
	if "complete" != status {
		logger.LogWarn(ctx, common.LogText("Stripe checkout.completed has unexpected status, ignored trade_no=%s status=%s client_ip=%s", referenceId, status, callerIp))
		return
	}

	paymentStatus := event.GetObjectValue("payment_status")
	if paymentStatus != "paid" {
		logger.LogInfo(ctx, common.LogText("Stripe Checkout payment not completed, waiting for async result trade_no=%s payment_status=%s client_ip=%s", referenceId, paymentStatus, callerIp))
		return
	}

	fulfillOrder(ctx, event, referenceId, customerId, callerIp)
}

// sessionAsyncPaymentSucceeded handles delayed payment methods (bank transfer, SEPA, etc.)
// that confirm payment after the checkout session completes.
func sessionAsyncPaymentSucceeded(ctx context.Context, event stripe.Event, callerIp string) {
	customerId := event.GetObjectValue("customer")
	referenceId := stripeEventTradeNo(ctx, event)
	logger.LogInfo(ctx, common.LogText("Stripe async payment succeeded trade_no=%s client_ip=%s", referenceId, callerIp))

	fulfillOrder(ctx, event, referenceId, customerId, callerIp)
}

// sessionAsyncPaymentFailed marks orders as failed when delayed payment methods
// ultimately fail (e.g. bank transfer not received, SEPA rejected).
func sessionAsyncPaymentFailed(ctx context.Context, event stripe.Event, callerIp string) {
	referenceId := stripeEventTradeNo(ctx, event)
	logger.LogWarn(ctx, common.LogText("Stripe async payment failed trade_no=%s client_ip=%s", referenceId, callerIp))

	if len(referenceId) == 0 {
		logger.LogWarn(ctx, common.LogText("Stripe async payment failed event missing order number client_ip=%s", callerIp))
		return
	}

	LockOrder(referenceId)
	defer UnlockOrder(referenceId)

	topUp := model.GetTopUpByTradeNo(referenceId)
	if topUp == nil {
		logger.LogWarn(ctx, common.LogText("Stripe async payment failed but local order not found trade_no=%s client_ip=%s", referenceId, callerIp))
		return
	}

	if topUp.PaymentProvider != model.PaymentProviderStripe {
		logger.LogWarn(ctx, common.LogText("Stripe async payment failed but order payment gateway mismatch trade_no=%s payment_provider=%s client_ip=%s", referenceId, topUp.PaymentProvider, callerIp))
		return
	}

	if topUp.Status != common.TopUpStatusPending {
		logger.LogInfo(ctx, common.LogText("Stripe async payment failed but order not pending, ignored trade_no=%s status=%s client_ip=%s", referenceId, topUp.Status, callerIp))
		return
	}

	topUp.Status = common.TopUpStatusFailed
	if err := topUp.Update(); err != nil {
		logger.LogError(ctx, common.LogText("Stripe failed to mark top-up order as failed trade_no=%s client_ip=%s error=%q", referenceId, callerIp, err.Error()))
		return
	}
	logger.LogInfo(ctx, common.LogText("Stripe top-up order marked as failed trade_no=%s client_ip=%s", referenceId, callerIp))
}

// fulfillOrder is the shared logic for crediting quota after payment is confirmed.
func fulfillOrder(ctx context.Context, event stripe.Event, referenceId string, customerId string, callerIp string) {
	if len(referenceId) == 0 {
		logger.LogWarn(ctx, common.LogText("Stripe order completion missing order number client_ip=%s", callerIp))
		return
	}

	LockOrder(referenceId)
	defer UnlockOrder(referenceId)
	// The invoice center invoices what Stripe collected, which a promotion
	// code or a plan's Stripe Price can make differ from the order's price.
	// The webhook answers 200 whatever happens here, so a failure is logged
	// and the order is still credited: a payment must never be dropped.
	subtotal, _ := strconv.ParseInt(event.GetObjectValue("amount_subtotal"), 10, 64)
	total, _ := strconv.ParseInt(event.GetObjectValue("amount_total"), 10, 64)
	if err := model.RecordStripeInvoiceAmount(referenceId, event.GetObjectValue("mode"), subtotal, total); err != nil {
		logger.LogError(ctx, common.LogText("Stripe failed to record the invoiceable amount trade_no=%s error=%q", referenceId, err.Error()))
	}
	payload := map[string]any{
		"customer":     customerId,
		"amount_total": event.GetObjectValue("amount_total"),
		"currency":     strings.ToUpper(event.GetObjectValue("currency")),
		"event_type":   string(event.Type),
	}
	if err := model.CompleteSubscriptionOrder(referenceId, common.GetJsonString(payload), model.PaymentProviderStripe, ""); err == nil {
		logger.LogInfo(ctx, common.LogText("Stripe subscription order processed trade_no=%s event_type=%s client_ip=%s", referenceId, string(event.Type), callerIp))
		return
	} else if err != nil && !errors.Is(err, model.ErrSubscriptionOrderNotFound) {
		logger.LogError(ctx, common.LogText("Stripe subscription order processing failed trade_no=%s event_type=%s client_ip=%s error=%q", referenceId, string(event.Type), callerIp, err.Error()))
		return
	}

	alreadyDone, err := model.RechargeStripe(referenceId, customerId, callerIp)
	if err != nil {
		logger.LogError(ctx, common.LogText("Stripe top-up processing failed trade_no=%s event_type=%s client_ip=%s error=%q", referenceId, string(event.Type), callerIp, err.Error()))
		return
	}
	if alreadyDone {
		logger.LogInfo(ctx, common.LogText("Stripe top-up already completed, duplicate event ignored trade_no=%s event_type=%s client_ip=%s", referenceId, string(event.Type), callerIp))
		return
	}

	currency := strings.ToUpper(event.GetObjectValue("currency"))
	logger.LogInfo(ctx, common.LogText("Stripe top-up succeeded trade_no=%s amount_total=%.2f currency=%s event_type=%s client_ip=%s", referenceId, float64(total)/100, currency, string(event.Type), callerIp))
}

func sessionExpired(ctx context.Context, event stripe.Event) {
	referenceId := stripeEventTradeNo(ctx, event)
	status := event.GetObjectValue("status")
	if "expired" != status {
		logger.LogWarn(ctx, common.LogText("Stripe checkout.expired has unexpected status, ignored trade_no=%s status=%s", referenceId, status))
		return
	}

	if len(referenceId) == 0 {
		logger.LogWarn(ctx, common.LogText("Stripe checkout.expired missing order number"))
		return
	}

	// Subscription order expiration
	LockOrder(referenceId)
	defer UnlockOrder(referenceId)
	if err := model.ExpireSubscriptionOrder(referenceId, model.PaymentProviderStripe); err == nil {
		logger.LogInfo(ctx, common.LogText("Stripe subscription order expired trade_no=%s", referenceId))
		return
	} else if err != nil && !errors.Is(err, model.ErrSubscriptionOrderNotFound) {
		logger.LogError(ctx, common.LogText("Stripe subscription order expiry processing failed trade_no=%s error=%q", referenceId, err.Error()))
		return
	}

	err := model.UpdatePendingTopUpStatus(referenceId, model.PaymentProviderStripe, common.TopUpStatusExpired)
	if errors.Is(err, model.ErrTopUpNotFound) {
		logger.LogWarn(ctx, common.LogText("Stripe top-up order not found, cannot mark as expired trade_no=%s", referenceId))
		return
	}
	if err != nil {
		logger.LogError(ctx, common.LogText("Stripe top-up order expiry processing failed trade_no=%s error=%q", referenceId, err.Error()))
		return
	}

	logger.LogInfo(ctx, common.LogText("Stripe top-up order expired trade_no=%s", referenceId))
}

// stripeCheckoutParams builds a one-time Checkout Session: one line item,
// named "productName ¥payMoney" so the CNY price, which the customer
// thinks in, sits in the larger product name, and described with the HKD
// amount, since Checkout always shows the charged currency biggest. It
// charges hkdCents in HKD only: Adaptive Pricing is off, so Checkout offers no local currency
// at Stripe's own, marked-up rate. methodTypes limits the Stripe payment
// methods offered; empty offers every method the dashboard enables for HKD
// and the amount. customerId is the customer's Stripe customer, or
// empty for a first checkout, which then creates one under email. An empty
// successURL or cancelURL returns to the wallet.
func stripeCheckoutParams(referenceId string, customerId string, email string, payMoney float64, hkdCents int64, productName string, methodTypes []string, successURL string, cancelURL string) *stripe.CheckoutSessionParams {
	if successURL == "" {
		successURL = paymentReturnPath("/wallet")
	}
	if cancelURL == "" {
		cancelURL = paymentReturnPath("/wallet")
	}

	params := &stripe.CheckoutSessionParams{
		ClientReferenceID: stripe.String(referenceId),
		Metadata:          map[string]string{stripeTradeNoKey: referenceId},
		SuccessURL:        stripe.String(successURL),
		CancelURL:         stripe.String(cancelURL),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
					Currency:   stripe.String(stripeCheckoutCurrency),
					UnitAmount: stripe.Int64(hkdCents),
					ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
						Name:        stripe.String(fmt.Sprintf("%s ¥%.2f", productName, payMoney)),
						Description: stripe.String(fmt.Sprintf("折合 HK$%.2f，按当日汇率", float64(hkdCents)/100)),
					},
				},
				Quantity: stripe.Int64(1),
			},
		},
		Mode:                stripe.String(string(stripe.CheckoutSessionModePayment)),
		AllowPromotionCodes: stripe.Bool(setting.StripePromotionCodesEnabled),
		AdaptivePricing:     &stripe.CheckoutSessionAdaptivePricingParams{Enabled: stripe.Bool(false)},
	}
	if len(methodTypes) > 0 {
		params.PaymentMethodTypes = stripe.StringSlice(methodTypes)
	}
	options := &stripe.CheckoutSessionPaymentMethodOptionsParams{}
	if len(methodTypes) == 0 || slices.Contains(methodTypes, "card") {
		options.Card = stripeCardChallenge()
	}
	if slices.Contains(methodTypes, "wechat_pay") {
		// Stripe requires the client when wechat_pay is listed; Checkout is
		// a web page.
		options.WeChatPay = &stripe.CheckoutSessionPaymentMethodOptionsWeChatPayParams{Client: stripe.String("web")}
	}
	if options.Card != nil || options.WeChatPay != nil {
		params.PaymentMethodOptions = options
	}

	if customerId == "" {
		if email != "" {
			params.CustomerEmail = stripe.String(email)
		}
		params.CustomerCreation = stripe.String(string(stripe.CheckoutSessionCustomerCreationAlways))
	} else {
		params.Customer = stripe.String(customerId)
	}
	return params
}

// stripeCardChallenge asks the issuer to challenge every card payment with
// 3D Secure. A frictionless or data-only authentication leaves fraud
// disputes with us; a completed challenge moves them to the issuer.
func stripeCardChallenge() *stripe.CheckoutSessionPaymentMethodOptionsCardParams {
	return &stripe.CheckoutSessionPaymentMethodOptionsCardParams{
		RequestThreeDSecure: stripe.String(string(stripe.CheckoutSessionPaymentMethodOptionsCardRequestThreeDSecureChallenge)),
	}
}

// genStripeLink opens a Checkout Session and returns the page the customer
// pays on.
func genStripeLink(params *stripe.CheckoutSessionParams) (string, error) {
	if !strings.HasPrefix(setting.StripeApiSecret, "sk_") && !strings.HasPrefix(setting.StripeApiSecret, "rk_") {
		return "", errors.New("invalid Stripe API key")
	}
	stripe.Key = setting.StripeApiSecret

	result, err := session.New(params)
	if err != nil {
		return "", err
	}
	return result.URL, nil
}

func getStripeMinTopup() int64 {
	minTopup := int64(setting.StripeMinTopUp)
	if operation_setting.GetQuotaDisplayType() == operation_setting.QuotaDisplayTypeTokens {
		minTopup *= int64(common.QuotaPerUnit)
	}
	return max(minTopup, getMinTopup())
}
