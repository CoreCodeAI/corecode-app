package model

import "reflect"

// CoreCode: a customer buys a model, not a channel. When several task plugins
// serve a model, the router picks one by priority and availability, so a list
// of providers on the pricing page offers a choice the customer does not have
// and names the suppliers. While every plugin charges exactly the model-level
// price, the list says nothing the model-level price does not, so it is
// dropped. It stays when any plugin is priced otherwise, since what a request
// costs then depends on the channel it lands on, and when a plugin also relays
// the model as chat, where it separates task prices from chat prices.
func dropUniformPluginVariants(pricing *Pricing, relayed bool) {
	if relayed || len(pricing.BillingPluginVariants) == 0 || pricing.BillingExpr == "" {
		return
	}
	for _, variant := range pricing.BillingPluginVariants {
		if variant.BillingMode != pricing.BillingMode ||
			variant.BillingExpr != pricing.BillingExpr ||
			!reflect.DeepEqual(variant.BillingUsageSchema, pricing.BillingUsageSchema) ||
			!reflect.DeepEqual(variant.BillingUsageExamples, pricing.BillingUsageExamples) {
			return
		}
	}
	pricing.BillingPluginVariants = nil
	// It describes requests outside the variants; with none listed, every
	// request pays the model-level price.
	pricing.OrdinaryPricing = false
}
