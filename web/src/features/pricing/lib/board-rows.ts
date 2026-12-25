/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { MODEL_ORDER_SORTS } from '../constants'
/**
 * CoreCode fork: search and sort for the price board's rows. The `search` and
 * `sort` URL params of /pricing carry the query and the sort key, so a filtered
 * list is a shareable link.
 */
import type { ModelOrder, PricingModel } from '../types'
import type { ParsedTaskTier } from './billing-expr'
import { compileBillingExpression } from './billing-expression/parser'
import { evaluateBillingExpression } from './billing-expression/runtime'
import { getDynamicPricingTiers, hasDynamicRequestRules } from './dynamic-price'
import type { BaseUnitPrices } from './unit-prices'

export const BOARD_SORTS = [
  'recommended',
  'requests',
  'tokens',
  'input',
  'output',
  'savings',
] as const
export type BoardSort = (typeof BOARD_SORTS)[number]

export const DEFAULT_BOARD_SORT: BoardSort = 'input'

export type BoardRow = {
  model: PricingModel
  base: BaseUnitPrices
  markup: number
}

/** A sort key from the URL, or the default for a missing or unknown one. */
export function parseBoardSort(value: string | undefined): BoardSort {
  return BOARD_SORTS.find((sort) => sort === value) ?? DEFAULT_BOARD_SORT
}

export function matchesModelSearch(
  model: PricingModel,
  query: string
): boolean {
  const needle = query.trim().toLowerCase()
  if (!needle) return true
  return (model.model_name ?? '').toLowerCase().includes(needle)
}

function priceOrInfinity(value: number): number {
  return Number.isFinite(value) ? value : Number.POSITIVE_INFINITY
}

/** Cheapest first for a price; the biggest saving first for `savings`. */
export function sortBoardRows<Row extends BoardRow>(
  rows: Row[],
  sort: BoardSort,
  modelOrder?: ModelOrder
): Row[] {
  if (MODEL_ORDER_SORTS.has(sort)) {
    // Models missing from the order follow it by name.
    const order = modelOrder?.[sort as keyof ModelOrder] ?? []
    const rank = new Map(order.map((name, index) => [name, index]))
    return [...rows].sort(
      (a, b) =>
        (rank.get(a.model.model_name) ?? order.length) -
          (rank.get(b.model.model_name) ?? order.length) ||
        a.model.model_name.localeCompare(b.model.model_name)
    )
  }
  const byInput = (a: Row, b: Row) => a.base.prices.input - b.base.prices.input
  const compare = (a: Row, b: Row): number => {
    if (sort === 'output') {
      return (
        priceOrInfinity(a.base.prices.output) -
          priceOrInfinity(b.base.prices.output) || byInput(a, b)
      )
    }
    // The group discount is shared, so the lower markup saves more.
    if (sort === 'savings') return a.markup - b.markup || byInput(a, b)
    return byInput(a, b)
  }
  return [...rows].sort(compare)
}

/** The image sizes the board prices; each is a size the server's rules recognise. */
export const IMAGE_SIZE_TIERS = ['1K', '2K', '4K'] as const

/** A request expression's fixed price is in millionths of a dollar. */
const REQUEST_COST_SCALE = 1_000_000

export type ExpressionPrice =
  | { kind: 'second'; usd: number }
  | { kind: 'image'; tiers: { size: string; usd: number }[] }

/** True when the only thing a request rule reads is the `size` parameter. */
function readsOnlySize(cond: string): boolean {
  return !/\w+\(/.test(cond.replaceAll('param("size")', ''))
}

/** A tier's price per second in USD, or null when it charges anything else. */
function tierSecondUsd(
  model: PricingModel,
  tier: ParsedTaskTier
): number | null {
  if (tier.constant !== 0) return null
  const fields = Object.keys(tier.unitPrices)
  if (fields.length !== 1) return null
  if (model.billing_usage_schema?.[fields[0]]?.unit !== 'second') return null
  const usd = tier.unitPrices[fields[0]]
  return Number.isFinite(usd) ? usd : null
}

/**
 * What a model priced by a billing expression costs, in USD before any group
 * ratio, or null when the expression is not one the board can summarise.
 * A per-second task model reports its price per second. An image expression
 * that varies only with `size` is evaluated at 1K, 2K and 4K, so every figure
 * is what the server charges; its stale `model_price` is never read.
 */
export function getExpressionPrice(
  model: PricingModel
): ExpressionPrice | null {
  if (model.billing_mode !== 'tiered_expr' || !model.billing_expr) return null
  if (model.billing_plugin_variants?.length) return null

  if (model.billing_usage_schema) {
    if (hasDynamicRequestRules(model)) return null
    const tiers = getDynamicPricingTiers(model)
    if (tiers.length !== 1) return null
    if (!Object.hasOwn(tiers[0], 'unitPrices')) return null
    const tier = tiers[0] as ParsedTaskTier
    if (tier.conditions.length > 0 || tier.conditionText) return null
    const usd = tierSecondUsd(model, tier)
    return usd === null ? null : { kind: 'second', usd }
  }

  const compiled = compileBillingExpression(model.billing_expr)
  if (compiled.status !== 'ready' || !compiled.variables.has('image_count')) {
    return null
  }
  if (!compiled.requestRules.every((rule) => readsOnlySize(rule.cond))) {
    return null
  }
  const tiers: { size: string; usd: number }[] = []
  for (const size of IMAGE_SIZE_TIERS) {
    const result = evaluateBillingExpression(compiled, {
      imageCount: 1,
      request: { body: { size } },
    })
    if (result.status !== 'success' || result.billingUnit !== 'request') {
      return null
    }
    tiers.push({ size, usd: result.cost / REQUEST_COST_SCALE })
  }
  return { kind: 'image', tiers }
}

function officialYuanOf(
  model: PricingModel,
  amount: number | undefined,
  usdExchangeRate: number
): number | null {
  const price = model.official_media_price
  if (!price || typeof amount !== 'number') return null
  const yuan = price.currency === 'USD' ? amount * usdExchangeRate : amount
  return Number.isFinite(yuan) && yuan > 0 ? yuan : null
}

/** The official price per second of video in yuan, or null when none is set. */
export function getOfficialSecondYuan(
  model: PricingModel,
  usdExchangeRate: number
): number | null {
  return officialYuanOf(
    model,
    model.official_media_price?.per_second,
    usdExchangeRate
  )
}

/** The official price of one image of a size tier in yuan, or null when none is set. */
export function getOfficialImageYuan(
  model: PricingModel,
  size: string,
  usdExchangeRate: number
): number | null {
  const tiers: Record<string, number | undefined> | undefined =
    model.official_media_price?.per_image
  return officialYuanOf(model, tiers?.[size], usdExchangeRate)
}

/**
 * The price per second, in USD before any group ratio, that a model's official
 * `per_second` is compared with: the first tier's. A model whose price varies
 * with resolution or sound has several tiers and one official figure, so the
 * operator sets that figure for the tier the expression lists first.
 */
function getLeadSecondUsd(model: PricingModel): number | null {
  if (model.billing_mode !== 'tiered_expr' || !model.billing_usage_schema) {
    return null
  }
  if (model.billing_plugin_variants?.length) return null
  if (hasDynamicRequestRules(model)) return null
  const tier = getDynamicPricingTiers(model).at(0)
  if (!tier || !Object.hasOwn(tier, 'unitPrices')) return null
  return tierSecondUsd(model, tier as ParsedTaskTier)
}

/**
 * The lowest share of its official price any per-second video among `models`
 * costs, or null when none can be compared. `yuanPerUsd` turns an expression's
 * price into what the customer pays: the group ratio times the recharge price.
 */
export function getBestVideoDiscount(
  models: PricingModel[],
  yuanPerUsd: number,
  usdExchangeRate: number
): number | null {
  let best: number | null = null
  for (const model of models) {
    const official = getOfficialSecondYuan(model, usdExchangeRate)
    const usd = getLeadSecondUsd(model)
    if (official === null || usd === null) continue
    const share = (usd * yuanPerUsd) / official
    if (best === null || share < best) best = share
  }
  return best
}
