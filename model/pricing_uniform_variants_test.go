package model

import (
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Three suppliers serve one model at the model-level price: public pricing
// shows the model, not the suppliers. A supplier priced otherwise brings the
// list back, since the price then depends on the channel.
func TestPricingDropsPluginVariantsThatAllChargeTheModelPrice(t *testing.T) {
	resetPricingEndpointTestTables(t)
	saved := config.GlobalConfig.ExportAllConfigs()
	t.Cleanup(func() { require.NoError(t, config.GlobalConfig.LoadFromDB(saved)) })
	keys := []string{"uniform-alpha", "uniform-beta", "uniform-gamma"}
	for _, key := range keys {
		source := strings.ReplaceAll(pricingUsagePluginSource("1.0.0", `{seconds:{type:"number",unit:"second"}}`), "pricing-usage-probe", key)
		_, err := jsplugin.DefaultRegistry.Register(source, jsplugin.Options{})
		require.NoError(t, err)
		t.Cleanup(func() { jsplugin.DefaultRegistry.Unregister(key) })
	}
	insertPricingEndpointChannel(t, 960, constant.ChannelTypeTaskPlugin, dto.ChannelOtherSettings{})
	insertPricingEndpointAbility(t, 960, "pricing-usage-model")
	const expression = `tier("base", u("seconds") * 0.64)`
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode":          `{"pricing-usage-model":"tiered_expr"}`,
		"billing_setting.billing_expr":          `{"pricing-usage-model":"tier(\"base\", u(\"seconds\") * 0.64)"}`,
		billing_setting.PluginBillingExprOption: `{}`,
	}))
	InvalidatePricingCache()
	uniform := pricingByModel(GetPricing())["pricing-usage-model"]
	assert.Empty(t, uniform.BillingPluginVariants)
	assert.False(t, uniform.OrdinaryPricing)
	assert.Equal(t, billing_setting.BillingModeTieredExpr, uniform.BillingMode)
	assert.Equal(t, expression, uniform.BillingExpr)
	assert.Equal(t, "second", uniform.BillingUsageSchema["seconds"].Unit)
	encoded, err := common.Marshal(uniform)
	require.NoError(t, err)
	for _, key := range keys {
		assert.NotContains(t, string(encoded), key)
	}

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		billing_setting.PluginBillingExprOption: `{"uniform-beta::pricing-usage-model":"tier(\"base\", u(\"seconds\") * 0.5)"}`,
	}))
	InvalidatePricingCache()
	priced := pricingByModel(GetPricing())["pricing-usage-model"].BillingPluginVariants
	require.Len(t, priced, 3)
	assert.Equal(t, expression, priced[0].BillingExpr)
	assert.Equal(t, `tier("base", u("seconds") * 0.5)`, priced[1].BillingExpr)
}
