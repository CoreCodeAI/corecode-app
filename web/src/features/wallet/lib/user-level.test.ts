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

import type { UserLevelInfo } from '../types'
import {
  currentUserLevel,
  nextUserLevel,
  userLevelAfterPaying,
  userLevelDiscount,
  userLevelTrackProgress,
} from './user-level'

const ladder: UserLevelInfo['levels'] = [
  { name: 'V2', min_paid: 20000, ratio: 0.98 },
  { name: 'V1', min_paid: 5000, ratio: 0.99 },
  { name: 'V6', min_paid: 1000000, ratio: 0.95 },
]

describe('user levels', () => {
  test('below the first level there is no level and V1 is next', () => {
    const info = { paid_total: 1200, levels: ladder }
    expect(currentUserLevel(info)).toBeNull()
    expect(nextUserLevel(info)).toEqual({
      name: 'V1',
      min_paid: 5000,
      ratio: 0.99,
      remaining: 3800,
    })
  })

  test('the highest level reached applies, at its exact amount', () => {
    const info = { paid_total: 20000, levels: ladder }
    expect(currentUserLevel(info)?.name).toBe('V2')
    expect(nextUserLevel(info)?.name).toBe('V6')
    expect(nextUserLevel(info)?.remaining).toBe(980000)
  })

  test('the top level has nothing next', () => {
    const info = { paid_total: 1500000, levels: ladder }
    expect(currentUserLevel(info)?.name).toBe('V6')
    expect(nextUserLevel(info)).toBeNull()
  })

  test('discounts read as whole or half percentages', () => {
    expect(userLevelDiscount(0.99)).toBe('1%')
    expect(userLevelDiscount(0.955)).toBe('4.5%')
    expect(userLevelDiscount(0.95)).toBe('5%')
  })

  test('the track puts each level at the centre of an equal column', () => {
    expect(userLevelTrackProgress({ paid_total: 0, levels: ladder })).toBe(0)
    // Halfway to V1, whose mark is at 1/6 of three columns.
    expect(
      userLevelTrackProgress({ paid_total: 2500, levels: ladder })
    ).toBeCloseTo(1 / 12)
    // Exactly at V2: the centre of the second column.
    expect(
      userLevelTrackProgress({ paid_total: 20000, levels: ladder })
    ).toBeCloseTo(1 / 2)
    // Halfway from V1 to V2.
    expect(
      userLevelTrackProgress({ paid_total: 12500, levels: ladder })
    ).toBeCloseTo(1 / 3)
    expect(userLevelTrackProgress({ paid_total: 2e6, levels: ladder })).toBe(1)
  })

  test('a payment that crosses a level names the level it reaches', () => {
    const info = { paid_total: 4000, levels: ladder }
    expect(userLevelAfterPaying(info, 999)).toBeNull()
    expect(userLevelAfterPaying(info, 1000)?.name).toBe('V1')
    expect(userLevelAfterPaying(info, 16000)?.name).toBe('V2')
    expect(
      userLevelAfterPaying({ paid_total: 6000, levels: ladder }, 100)
    ).toBeNull()
  })
})
