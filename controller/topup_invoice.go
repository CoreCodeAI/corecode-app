package controller

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"

	"github.com/gin-gonic/gin"
	"github.com/stripe/stripe-go/v81"
	"github.com/stripe/stripe-go/v81/customer"
	"github.com/stripe/stripe-go/v81/invoice"
	"github.com/stripe/stripe-go/v81/invoiceitem"
)

const stripeInvoiceTaxIdField = "Customer tax ID"

var (
	stripeCountryPattern = regexp.MustCompile(`^[A-Z]{2}$`)
	// Stripe dates its documents in the account's time zone, Hong Kong.
	stripeAccountZone = time.FixedZone("HKT", 8*60*60)

	errStripeInvoiceUnavailable error = common.NewMessage("This order cannot be invoiced through Stripe")
)

// topUpInvoiceBuyer is who a Stripe invoice is billed to.
type topUpInvoiceBuyer struct {
	Name       string `json:"name"`
	TaxId      string `json:"tax_id"`
	Country    string `json:"country"`
	Line1      string `json:"line1"`
	Line2      string `json:"line2"`
	City       string `json:"city"`
	State      string `json:"state"`
	PostalCode string `json:"postal_code"`
}

// normalize trims the buyer's fields and reports whether Stripe can print
// them.
func (buyer *topUpInvoiceBuyer) normalize() bool {
	for _, field := range []*string{&buyer.Name, &buyer.TaxId, &buyer.Country, &buyer.Line1, &buyer.Line2, &buyer.City, &buyer.State, &buyer.PostalCode} {
		*field = strings.TrimSpace(*field)
		if utf8.RuneCountInString(*field) > 100 {
			return false
		}
	}
	return buyer.Name != "" && buyer.Line1 != "" && stripeCountryPattern.MatchString(buyer.Country)
}

type createTopUpInvoiceRequest struct {
	TradeNo string `json:"trade_no"`
	topUpInvoiceBuyer
}

// stripeInvoiceAttachPaymentParams is the body of Stripe's attach_payment,
// which this version of the SDK has no method for.
type stripeInvoiceAttachPaymentParams struct {
	stripe.Params `form:"*"`
	PaymentIntent *string `form:"payment_intent"`
}

// GetTopUpInvoice answers the Stripe invoice of a paid Stripe top-up, for its
// owner or an administrator: the PDF's link when the invoice is issued, and
// otherwise the buyer of the customer's latest one, to fill the form with.
// The link expires, so it is read from Stripe on every request.
func GetTopUpInvoice(c *gin.Context) {
	topUp, paid, ok := invoiceableStripeTopUp(c, c.Query("trade_no"))
	if !ok {
		return
	}
	issued, buyer, err := findStripeInvoice(paid.Customer.ID, topUp.TradeNo)
	if err != nil {
		stripeInvoiceFailed(c, topUp, err)
		return
	}
	if issued != nil && issued.Status == stripe.InvoiceStatusPaid {
		common.ApiSuccess(c, gin.H{"url": issued.InvoicePDF, "number": issued.Number})
		return
	}
	held, err := model.InvoiceApplicationHoldsTopUp(topUp)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if held {
		common.ApiError(c, model.ErrInvoiceOrderClaimed)
		return
	}
	common.ApiSuccess(c, gin.H{"url": "", "buyer": buyer})
}

// CreateTopUpInvoice issues the Stripe invoice of a paid Stripe top-up and
// answers its PDF's link. An invoice already issued is answered as it is:
// Stripe does not let a paid invoice change.
func CreateTopUpInvoice(c *gin.Context) {
	var request createTopUpInvoiceRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil || !request.normalize() {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	topUp, paid, ok := invoiceableStripeTopUp(c, request.TradeNo)
	if !ok {
		return
	}
	issued, err := issueStripeInvoice(c.Request.Context(), topUp, paid, request.topUpInvoiceBuyer)
	if errors.Is(err, model.ErrInvoiceOrderClaimed) || errors.Is(err, errStripeInvoiceUnavailable) {
		common.ApiError(c, err)
		return
	}
	if err != nil {
		stripeInvoiceFailed(c, topUp, err)
		return
	}
	logger.LogInfo(c.Request.Context(), common.LogText("Stripe invoice issued trade_no=%s invoice=%s operator=%d", topUp.TradeNo, issued.ID, c.GetInt("id")))
	common.ApiSuccess(c, gin.H{"url": issued.InvoicePDF, "number": issued.Number})
}

func stripeInvoiceFailed(c *gin.Context, topUp *model.TopUp, err error) {
	logger.LogError(c.Request.Context(), common.LogText("Stripe failed to prepare the invoice trade_no=%s error=%q", topUp.TradeNo, err.Error()))
	common.ApiErrorT(c, "Failed to load the invoice")
}

// invoiceableStripeTopUp reads a paid Stripe top-up and its charge, for its
// owner or an administrator, and answers the request itself when there is
// none. Every reason gets the same answer, so the endpoint does not tell which
// order numbers exist.
func invoiceableStripeTopUp(c *gin.Context, tradeNo string) (*model.TopUp, *stripe.Charge, bool) {
	topUp := model.GetTopUpByTradeNo(tradeNo)
	if topUp == nil || (topUp.UserId != c.GetInt("id") && c.GetInt("role") < common.RoleAdminUser) ||
		topUp.PaymentProvider != model.PaymentProviderStripe || topUp.Status != common.TopUpStatusSuccess {
		common.ApiError(c, errStripeInvoiceUnavailable)
		return nil, nil, false
	}
	if !strings.HasPrefix(setting.StripeApiSecret, "sk_") && !strings.HasPrefix(setting.StripeApiSecret, "rk_") {
		common.ApiErrorT(c, "Payment information has not been configured by administrator")
		return nil, nil, false
	}
	paid, err := stripePaidCharge(topUp)
	if err != nil {
		stripeInvoiceFailed(c, topUp, err)
		return nil, nil, false
	}
	if paid == nil || paid.Customer == nil || paid.PaymentIntent == nil {
		common.ApiError(c, errStripeInvoiceUnavailable)
		return nil, nil, false
	}
	return topUp, paid, true
}

// findStripeInvoice returns the customer's invoice for tradeNo, or nil, and
// the buyer of the latest invoice issued to that customer for any top-up.
func findStripeInvoice(customerId string, tradeNo string) (*stripe.Invoice, *topUpInvoiceBuyer, error) {
	var found *stripe.Invoice
	var buyer *topUpInvoiceBuyer
	invoices := invoice.List(&stripe.InvoiceListParams{Customer: stripe.String(customerId)})
	for invoices.Next() {
		candidate := invoices.Invoice()
		reference := candidate.Metadata[stripeTradeNoKey]
		if reference == "" || candidate.Status == stripe.InvoiceStatusVoid {
			continue
		}
		if buyer == nil && candidate.Status == stripe.InvoiceStatusPaid && candidate.CustomerAddress != nil {
			address := candidate.CustomerAddress
			buyer = &topUpInvoiceBuyer{
				Name: candidate.CustomerName, Country: address.Country, Line1: address.Line1, Line2: address.Line2,
				City: address.City, State: address.State, PostalCode: address.PostalCode,
			}
			for _, field := range candidate.CustomFields {
				if field.Name == stripeInvoiceTaxIdField {
					buyer.TaxId = field.Value
				}
			}
		}
		if reference == tradeNo {
			found = candidate
			break
		}
	}
	return found, buyer, invoices.Err()
}

// issueStripeInvoice takes topUp's invoice from wherever an earlier attempt
// left it to paid: it opens a draft, writes the buyer and the payment on it,
// finalizes it, and attaches the PaymentIntent that already paid the order,
// which settles it without another charge. Nothing is emailed. The draft and
// its line carry idempotency keys, so two requests at once share one invoice.
func issueStripeInvoice(ctx context.Context, topUp *model.TopUp, paid *stripe.Charge, buyer topUpInvoiceBuyer) (*stripe.Invoice, error) {
	current, _, err := findStripeInvoice(paid.Customer.ID, topUp.TradeNo)
	if err != nil {
		return nil, err
	}
	if current != nil && current.Status == stripe.InvoiceStatusPaid {
		return current, nil
	}
	if paid.AmountRefunded > 0 {
		return nil, errStripeInvoiceUnavailable
	}
	claimed, err := model.ClaimTopUpForStripeInvoice(topUp)
	if err != nil {
		return nil, err
	}
	if current == nil {
		current, err = openStripeInvoice(topUp, paid)
		if err != nil {
			// A refusal means no invoice exists. A timeout, a conflict with a
			// request in flight or a server error does not, so the order
			// stays held and the next attempt goes on from there.
			var refusal *stripe.Error
			if claimed && errors.As(err, &refusal) && refusal.HTTPStatusCode >= 400 && refusal.HTTPStatusCode < 500 &&
				refusal.HTTPStatusCode != http.StatusConflict && refusal.HTTPStatusCode != http.StatusTooManyRequests {
				if releaseErr := model.ReleaseStripeInvoiceClaim(topUp); releaseErr != nil {
					logger.LogError(ctx, common.LogText("Stripe invoice claim was not released trade_no=%s error=%q", topUp.TradeNo, releaseErr.Error()))
				}
			}
			return nil, err
		}
	}
	if current.Status == stripe.InvoiceStatusDraft {
		current, err = finalizeStripeInvoice(topUp, paid, current, buyer)
		if err != nil {
			return nil, err
		}
	}
	settled := &stripe.Invoice{}
	err = stripe.GetBackend(stripe.APIBackend).Call(http.MethodPost,
		stripe.FormatURLPath("/v1/invoices/%s/attach_payment", current.ID), stripe.Key,
		&stripeInvoiceAttachPaymentParams{PaymentIntent: stripe.String(paid.PaymentIntent.ID)}, settled)
	if err != nil {
		return nil, err
	}
	if settled.Status != stripe.InvoiceStatusPaid {
		return nil, errors.New("the invoice is " + string(settled.Status) + " after its payment was attached")
	}
	return settled, nil
}

func openStripeInvoice(topUp *model.TopUp, paid *stripe.Charge) (*stripe.Invoice, error) {
	params := &stripe.InvoiceParams{
		Customer:                    stripe.String(paid.Customer.ID),
		Currency:                    stripe.String(string(paid.Currency)),
		CollectionMethod:            stripe.String(string(stripe.InvoiceCollectionMethodSendInvoice)),
		DaysUntilDue:                stripe.Int64(0),
		AutoAdvance:                 stripe.Bool(false),
		PendingInvoiceItemsBehavior: stripe.String("exclude"),
	}
	params.AddMetadata(stripeTradeNoKey, topUp.TradeNo)
	params.SetIdempotencyKey("topup-invoice-" + topUp.TradeNo)
	return invoice.New(params)
}

func finalizeStripeInvoice(topUp *model.TopUp, paid *stripe.Charge, draft *stripe.Invoice, buyer topUpInvoiceBuyer) (*stripe.Invoice, error) {
	// A draft an earlier attempt left may have its line; Stripe forgets an
	// idempotency key after a day.
	if draft.Total == 0 {
		line := &stripe.InvoiceItemParams{
			Customer:    stripe.String(paid.Customer.ID),
			Invoice:     stripe.String(draft.ID),
			Amount:      stripe.Int64(paid.Amount),
			Currency:    stripe.String(string(paid.Currency)),
			Description: stripe.String("Account balance top-up"),
		}
		line.SetIdempotencyKey("topup-invoice-line-" + topUp.TradeNo)
		if _, err := invoiceitem.New(line); err != nil {
			return nil, err
		}
	}
	// Stripe prints the buyer from the customer, copied on finalizing, and
	// writes the document in the customer's first language.
	_, err := customer.Update(paid.Customer.ID, &stripe.CustomerParams{
		Name: stripe.String(buyer.Name),
		Address: &stripe.AddressParams{
			Country: stripe.String(buyer.Country), Line1: stripe.String(buyer.Line1), Line2: stripe.String(buyer.Line2),
			City: stripe.String(buyer.City), State: stripe.String(buyer.State), PostalCode: stripe.String(buyer.PostalCode),
		},
		PreferredLocales: stripe.StringSlice([]string{"en"}),
	})
	if err != nil {
		return nil, err
	}
	// The PDF keeps the amount due it was finalized with, so the payment is
	// written on it.
	paidOn := time.Unix(paid.Created, 0).In(stripeAccountZone).Format("January 2, 2006")
	fields := []*stripe.InvoiceCustomFieldParams{
		{Name: stripe.String("Order number"), Value: stripe.String(topUp.TradeNo)},
		{Name: stripe.String("Payment status"), Value: stripe.String("Paid on " + paidOn)},
	}
	if buyer.TaxId != "" {
		fields = append(fields, &stripe.InvoiceCustomFieldParams{Name: stripe.String(stripeInvoiceTaxIdField), Value: stripe.String(buyer.TaxId)})
	}
	_, err = invoice.Update(draft.ID, &stripe.InvoiceParams{
		CustomFields: fields,
		Footer:       stripe.String("Paid in full on " + paidOn + ". No payment is due."),
		Rendering:    &stripe.InvoiceRenderingParams{PDF: &stripe.InvoiceRenderingPDFParams{PageSize: stripe.String("a4")}},
	})
	if err != nil {
		return nil, err
	}
	return invoice.FinalizeInvoice(draft.ID, &stripe.InvoiceFinalizeInvoiceParams{AutoAdvance: stripe.Bool(false)})
}
