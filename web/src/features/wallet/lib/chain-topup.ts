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
 * The on-chain top-up priced in the display currency, for a wallet whose only
 * way to add funds is the on-chain deposit (chain_deposit_amount_options set,
 * as on iskraapi.com in rubles). The deposit address takes any amount; the
 * server credits each coin at the wallet's rate and reads each credit's bonus
 * tier in the display currency (ChainDepositBonusTiers). These helpers show a
 * customer how many coins an amount takes and what bonus it earns, by the
 * same rules.
 */
import { getCurrencyDisplay } from '@/lib/currency'

export interface ChainBonusTier {
  /** Least amount, in the display currency, that earns this tier */
  threshold: number
  /** Bonus as a fraction of the credit (0.02 = 2%) */
  rate: number
}

/** Display currency per coin: 82 when the console shows rubles at 82 per USD. */
export function displayUnitsPerCoin(): number {
  const { meta } = getCurrencyDisplay()
  if (meta.kind === 'tokens') return 1
  return meta.exchangeRate > 0 ? meta.exchangeRate : 1
}

/**
 * The least whole-cent number of coins the server reads as at least amount:
 * it floors coins × rate, so one cent less may fall short of the amount and
 * of its bonus tier.
 */
export function coinsForAmount(amount: number, rate: number): number {
  if (!(amount > 0) || !(rate > 0)) return 0
  let cents = Math.ceil((amount * 100) / rate)
  // Float division may land a cent short; step up until it reaches.
  while ((cents * rate) / 100 < amount - 1e-9) cents += 1
  return cents / 100
}

/** The tiers, valid ones only, smallest first. */
export function chainBonusTiers(
  tiers: Record<string, number> | undefined
): ChainBonusTier[] {
  if (!tiers) return []
  return Object.entries(tiers)
    .map(([threshold, rate]) => ({
      threshold: Number(threshold),
      rate: Number(rate),
    }))
    .filter(
      (tier) =>
        Number.isFinite(tier.threshold) &&
        tier.threshold > 0 &&
        Number.isFinite(tier.rate) &&
        tier.rate > 0
    )
    .sort((a, b) => a.threshold - b.threshold)
}

/** The tier an amount earns: the highest threshold at or below it. */
export function chainBonusTierFor(
  tiers: ChainBonusTier[],
  amount: number
): ChainBonusTier | null {
  let found: ChainBonusTier | null = null
  for (const tier of tiers) {
    if (tier.threshold <= amount) found = tier
  }
  return found
}

/** The next tier above an amount, for a "top up N more" hint. */
export function nextChainBonusTier(
  tiers: ChainBonusTier[],
  amount: number
): ChainBonusTier | null {
  return tiers.find((tier) => tier.threshold > amount) ?? null
}

/** A rate as a percent without float noise: 0.03 is 3. */
export function bonusPercent(rate: number): number {
  return Number((rate * 100).toFixed(2))
}
