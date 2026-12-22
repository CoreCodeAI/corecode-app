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
import { describe, expect, it } from 'vitest'

import {
  chainBonusTierFor,
  chainBonusTiers,
  coinsForAmount,
  nextChainBonusTier,
} from '../chain-topup'

describe('coinsForAmount', () => {
  it.each([
    [10000, 82, 121.96],
    [500, 82, 6.1],
    [299, 82, 3.65],
    [100000, 82, 1219.52],
    [100, 1, 100],
  ])('%d at %d per coin takes %d coins', (amount, rate, coins) => {
    expect(coinsForAmount(amount, rate)).toBe(coins)
  })

  it('a cent less than the answer falls short of the amount', () => {
    // The server floors coins × rate; 121.95 USDT is 9,999.90 rubles.
    expect(Math.floor(121.95 * 82)).toBeLessThan(10000)
    expect(Math.floor(coinsForAmount(10000, 82) * 82)).toBeGreaterThanOrEqual(
      10000
    )
  })

  it('no amount or no rate takes no coins', () => {
    expect(coinsForAmount(0, 82)).toBe(0)
    expect(coinsForAmount(100, 0)).toBe(0)
  })
})

describe('bonus tiers', () => {
  const tiers = chainBonusTiers({
    '100000': 0.05,
    '10000': 0.02,
    '50000': 0.03,
    bad: 0.5,
    '200': 0,
  })

  it('keeps valid tiers, smallest first', () => {
    expect(tiers.map((tier) => tier.threshold)).toEqual([10000, 50000, 100000])
  })

  it('an amount earns the highest tier at or below it', () => {
    expect(chainBonusTierFor(tiers, 9999)).toBeNull()
    expect(chainBonusTierFor(tiers, 10000)?.rate).toBe(0.02)
    expect(chainBonusTierFor(tiers, 99999)?.rate).toBe(0.03)
    expect(chainBonusTierFor(tiers, 250000)?.rate).toBe(0.05)
  })

  it('the next tier is the first above the amount', () => {
    expect(nextChainBonusTier(tiers, 3000)?.threshold).toBe(10000)
    expect(nextChainBonusTier(tiers, 10000)?.threshold).toBe(50000)
    expect(nextChainBonusTier(tiers, 100000)).toBeNull()
  })
})
