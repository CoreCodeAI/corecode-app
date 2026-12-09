# Agent Note: Show one price for a model several suppliers serve alike

Status: implemented

## Problem

On 2026-12-09, the three Seedance models were served by four task plugins: `seedance-wan`
(吱吱鼠), `seedance-starcreate` (星创AI), `seedance-megaviews` and `seedance-aotian`. Each
plugin charges the model-level price; the router picks a channel by priority and availability.

`GetPricing` lists a model's plugins as `billing_plugin_variants` whenever two or more serve a
model priced by an expression. So `/pricing` showed 「4 个服务方」 in `seedance-2.5-720p`'s
details, one row per plugin, each named after its supplier
(「Seedance 视频（AoTian）」 and so on). The board's per-second table, which cannot summarise a
model with variants, showed 「查看价格详情」 instead of ¥0.64 / 秒. The public `/api/pricing`
response named every supplier.

The operator asked that customers see one model: they do not choose a channel, so the page
should not show channels.

## Decision

`dropUniformPluginVariants` (`model/pricing_uniform_variants.go`) runs after the variants are
built. When every variant has the model-level billing mode, expression, usage schema and
examples, it clears the list and `OrdinaryPricing`. The console then prices the model from its
model-level fields, as it does any per-second model with one plugin: one price on the board and
in the details, and no plugin names in the response.

The list stays in two cases:

- **A plugin is priced otherwise** (a `billing_setting.plugin_billing_expr` override, or a
  plugin whose usage the model-level expression cannot price). A request's cost then depends on
  the channel it lands on, and the list is the only place that says so.
- **A plugin also relays the model as chat.** Upstream's variant row there separates the task
  price from the chat price (`TestPluginTaskPricesBesideAChatPrice`, case `dual-usage`).

The admin pricing editor reads its variants from the model-pricing snapshot, not from
`/api/pricing`, so it still lists every plugin.

## Alternatives considered

- **Hide the list in the console.** The public JSON would still name the suppliers, and the
  board's summary would still fail on a model with variants.
- **Never publish variants.** A plugin with its own price would then be billed at a price the
  page does not show.

## Rollout

Server only; the console in production already handles a model without variants. The change
takes effect when the pricing cache next refreshes after the server release.

## Verification

- `TestPricingDropsPluginVariantsThatAllChargeTheModelPrice`: three plugins at the model-level
  price publish no variants and no plugin key in the encoded pricing; overriding one plugin's
  price brings all three back. With the call disabled, the test fails on the variant list and
  on each key in the JSON.
- `go test ./model/` and the controller's pricing, model-list and model-management tests pass.
- `price-board-media.test.tsx` already expects a per-second model without variants to show
  `¥0.48 / second`.
