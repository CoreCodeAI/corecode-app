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
import { describe, expect, test } from 'vitest'

import type { PricingModel } from '../../types'
import {
  getBillingDiscount,
  getDiscountKind,
  getGroupMarkupFloor,
  getMarkupHelp,
  isCnyListed,
} from '../billing-discount'

describe('getBillingDiscount', () => {
  test('a ¥1-per-$1 recharge at 6.9 and a 2.5× group is about 0.362', () => {
    const discount = getBillingDiscount({
      price: 1,
      usdExchangeRate: 6.9,
      groupRatio: 2.5,
    })
    expect(discount.exchange).toBeCloseTo(0.145, 3)
    expect(discount.group).toBe(2.5)
    expect(discount.combined).toBeCloseTo(0.362, 3)
    expect(getDiscountKind(discount.combined)).toBe('discount')
  })

  test('recharging at the exchange rate leaves only the group ratio', () => {
    const discount = getBillingDiscount({
      price: 7.3,
      usdExchangeRate: 7.3,
      groupRatio: 1.5,
    })
    expect(discount.exchange).toBe(1)
    expect(discount.combined).toBe(1.5)
    expect(getDiscountKind(discount.combined)).toBe('markup')
  })
})

describe('getDiscountKind', () => {
  test('treats a factor that rounds to 1 as parity', () => {
    expect(getDiscountKind(0.998)).toBe('same')
    expect(getDiscountKind(1.004)).toBe('same')
    expect(getDiscountKind(0.99)).toBe('discount')
  })
})

function tokenModel(name: string, markup?: number): PricingModel {
  return {
    id: 0,
    model_name: name,
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 4,
    cache_ratio: 0.02,
    official_price_markup: markup,
  } as PricingModel
}

describe('getGroupMarkupFloor', () => {
  test('is 1 when any token-priced model has no markup, as in a Claude group', () => {
    expect(
      getGroupMarkupFloor([
        tokenModel('claude-fable-5-2', 1.5),
        tokenModel('claude-opus-5-5'),
      ])
    ).toBe(1)
  })

  test('is the smallest markup when every token-priced model carries one', () => {
    expect(
      getGroupMarkupFloor([
        tokenModel('deepseek-flash', 6.8),
        tokenModel('claude-fable-5-2', 7.5),
      ])
    ).toBe(6.8)
  })

  test('is 1 for a group with no token-priced model', () => {
    const image = {
      id: 0,
      model_name: 'gpt-image-2',
      quota_type: 1,
      model_ratio: 0,
      model_price: 0.075,
      official_price_markup: 3,
    } as PricingModel
    expect(getGroupMarkupFloor([image])).toBe(1)
    expect(getGroupMarkupFloor([])).toBe(1)
  })
})

describe('getMarkupHelp', () => {
  test('claims a higher cost only for a price above the official one', () => {
    expect(getMarkupHelp(1.5)).toMatch(/costs more to serve/)
    expect(getMarkupHelp(0.4)).not.toMatch(/costs more/)
  })
})

describe('isCnyListed', () => {
  test('is true when the markup is the exchange rate, within half a cent', () => {
    expect(isCnyListed(6.8, 6.8)).toBe(true)
    expect(isCnyListed(6.804, 6.8)).toBe(true)
  })

  test('is false for a real surcharge or a slightly different rate', () => {
    expect(isCnyListed(1.5, 6.8)).toBe(false)
    expect(isCnyListed(6.666667, 6.8)).toBe(false)
    expect(isCnyListed(6.8, 6.9)).toBe(false)
  })
})
