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
/**
 * CoreCode fork: the currency the price board and the Claude Code estimate
 * show. Every figure starts in the site's base currency: what a customer pays
 * (`price`, base currency per $1 of credit, times the credit spent) or the
 * official price converted at `usd_exchange_rate`. The base is the yuan on
 * corecode.live and the ruble on iskraapi.com; a reader picks how it is shown:
 *
 * - The base currency: as it is, which is what a customer is charged.
 * - USD: base ÷ the site's reference rate (`usd_exchange_rate`), so the
 *   official price reads as the vendor's USD list price and every saving keeps
 *   its share.
 * - HKD (yuan base only): yuan × what Stripe Checkout charges in HKD for one
 *   yuan (`hkd_per_cny` in /api/pricing); offered only while the server has a
 *   rate.
 *
 * `price_board_currencies` in /api/status lists the currencies a site offers,
 * its default first; a list naming RUB makes the ruble the base. An empty or
 * missing list is CoreCode's: CNY base, USD, CNY and HKD offered, and with no
 * pick in the URL or in storage the currency follows the reader's interface
 * language (`defaultPriceCurrency`).
 */
export const PRICE_CURRENCIES = ['usd', 'cny', 'hkd', 'rub'] as const
export type PriceCurrency = (typeof PRICE_CURRENCIES)[number]

/** A currency a site charges in, which every figure starts in. */
export type PriceBase = 'cny' | 'rub'

/** CoreCode's offer, in the order its menu lists it. */
const CORECODE_CURRENCIES: readonly PriceCurrency[] = ['usd', 'cny', 'hkd']

const SYMBOL: Record<PriceCurrency, string> = {
  usd: '$',
  cny: '¥',
  hkd: 'HK$',
  rub: '₽',
}

export const PRICE_CURRENCY_LABEL: Record<PriceCurrency, string> = {
  usd: 'USD $',
  cny: 'CNY ¥',
  hkd: 'HKD HK$',
  rub: 'RUB ₽',
}

export function parsePriceCurrency(
  value: string | null | undefined
): PriceCurrency | null {
  return PRICE_CURRENCIES.find((code) => code === value) ?? null
}

/**
 * The currencies `price_board_currencies` names, lower-cased, in order, each
 * once; unknown codes are dropped.
 */
export function configuredPriceCurrencies(raw: unknown): PriceCurrency[] {
  if (!Array.isArray(raw)) return []
  const codes: PriceCurrency[] = []
  for (const value of raw) {
    if (typeof value !== 'string') continue
    const code = parsePriceCurrency(value.trim().toLowerCase())
    if (code && !codes.includes(code)) codes.push(code)
  }
  return codes
}

// The last currency a reader picked, used when the URL names none. Each site
// keeps its own key, as it did before both shared one console.
function currencyKey(base: PriceBase): string {
  return base === 'rub' ? 'iskra:pricing-currency' : 'corecode:pricing-currency'
}

export function readStoredPriceCurrency(
  base: PriceBase = 'cny'
): PriceCurrency | null {
  try {
    return parsePriceCurrency(localStorage.getItem(currencyKey(base)))
  } catch {
    return null
  }
}

export function storePriceCurrency(
  value: PriceCurrency,
  base: PriceBase = 'cny'
): void {
  try {
    localStorage.setItem(currencyKey(base), value)
  } catch {
    // Private mode: the URL still carries the choice.
  }
}

export type PriceRates = {
  /** Base currency per US dollar, the site's reference rate. */
  usdExchangeRate: number
  /** HKD charged per yuan; 0 or missing when the server has no rate. */
  hkdPerCny?: number
  /** The site's `price_board_currencies`; empty or missing is CoreCode's. */
  configured?: readonly PriceCurrency[]
}

/** The currency every figure starts in: the ruble when the site offers it. */
export function priceBase(rates: Pick<PriceRates, 'configured'>): PriceBase {
  return rates.configured?.includes('rub') ? 'rub' : 'cny'
}

/**
 * The currency a reader sees before picking one. A site that lists its
 * currencies shows the first it can. Otherwise, from the language i18next
 * resolved (the console's `zhCN`/`zhTW` codes or a BCP-47 tag): Traditional
 * Chinese (zh-TW, zh-HK, zh-MO, zh-Hant*) is HKD while the server has a rate,
 * other Chinese is CNY, every other language is USD, and a missing language is
 * CNY, the yuan a customer is charged.
 */
export function defaultPriceCurrency(
  language: string | null | undefined,
  rates: Pick<PriceRates, 'hkdPerCny' | 'configured'>
): PriceCurrency {
  if (rates.configured?.length) {
    return (
      availablePriceCurrencies({ usdExchangeRate: 1, ...rates })[0] ??
      priceBase(rates)
    )
  }
  const tag = (language ?? '').toLowerCase().replaceAll(/[-_]/g, '')
  if (!tag) return 'cny'
  if (!tag.startsWith('zh')) return 'usd'
  const traditional =
    tag === 'zhtw' ||
    tag === 'zhhk' ||
    tag === 'zhmo' ||
    tag.startsWith('zhhant')
  return traditional && (rates.hkdPerCny ?? 0) > 0 ? 'hkd' : 'cny'
}

/**
 * The currencies the site offers and the rates allow: USD and the base
 * always, HKD only on a yuan base with a rate, the other base never.
 */
export function availablePriceCurrencies(rates: PriceRates): PriceCurrency[] {
  const base = priceBase(rates)
  const possible = (code: PriceCurrency) =>
    code === 'usd' ||
    code === base ||
    (code === 'hkd' && base === 'cny' && (rates.hkdPerCny ?? 0) > 0)
  const offer = rates.configured?.length
    ? rates.configured
    : CORECODE_CURRENCIES
  return offer.filter(possible)
}

export type PriceMoney = {
  currency: PriceCurrency
  /** The currency the amounts passed in are in. */
  base: PriceBase
  symbol: string
  /** A base-currency amount in the chosen currency. */
  convert: (amount: number) => number
  /** A base-currency amount in the chosen currency, with its symbol. */
  format: (amount: number) => string
}

/**
 * How to show base-currency amounts in `wanted`, or in the site's default
 * when the rates cannot give it. At most four decimals, no trailing zeros:
 * "$0.5588", "¥3.8", "HK$4.1382", "₽45.84".
 */
export function priceMoney(
  wanted: PriceCurrency,
  rates: PriceRates
): PriceMoney {
  const base = priceBase(rates)
  const currency = availablePriceCurrencies(rates).includes(wanted)
    ? wanted
    : defaultPriceCurrency(undefined, rates)
  const perBaseBy: Record<PriceCurrency, number> = {
    usd: 1 / Math.max(rates.usdExchangeRate, 0.001),
    cny: 1,
    hkd: rates.hkdPerCny ?? 0,
    rub: 1,
  }
  const perBase = perBaseBy[currency]
  const convert = (amount: number) => amount * perBase
  return {
    currency,
    base,
    symbol: SYMBOL[currency],
    convert,
    format: (amount) =>
      `${SYMBOL[currency]}${Number(convert(amount).toFixed(4)).toLocaleString(
        'en-US',
        { maximumFractionDigits: 4 }
      )}`,
  }
}

/** Yuan shown as yuan: the board's view when its caller passes no currency. */
export const CNY_MONEY = priceMoney('cny', { usdExchangeRate: 1 })
