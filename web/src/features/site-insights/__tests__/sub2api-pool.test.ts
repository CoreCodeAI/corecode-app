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
  dailyTotals,
  hourPoints,
  poolSummary,
  sortAccounts,
  spendRate,
  upcomingResets,
  weeklyUnused,
  windowLeft,
} from '../sub2api-pool'
import type { Sub2APIHour, Sub2APIQuotaAccount } from '../sub2api-quota'

const HOUR = 3_600_000
// 10:30 UTC: half an hour into the open hour.
const NOW = Date.UTC(2026, 11, 8, 10, 30)
const at = (ms: number) => new Date(ms).toISOString()

function account(
  overrides: Partial<Sub2APIQuotaAccount> = {}
): Sub2APIQuotaAccount {
  return {
    id: 1,
    platform: 'anthropic',
    available: true,
    sampled_at: at(NOW),
    five_hour: null,
    seven_day: null,
    ...overrides,
  }
}

function hour(offset: number, spend: number, left = 0): Sub2APIHour {
  return {
    hour: at(Date.UTC(2026, 11, 8, 10) + offset * HOUR),
    platform: 'anthropic',
    spend,
    left_usd: left,
    left_accounts: left > 0 ? 1 : 0,
    available: 1,
    accounts: 1,
  }
}

describe('windowLeft', () => {
  it('reads the unused share of a measured capacity', () => {
    const left = windowLeft(
      { utilization: 25, resets_at: at(NOW + HOUR), capacity_usd: 80 },
      NOW
    )
    expect(left).toEqual({ left: 60, capacity: 80, source: 'window' })
  })

  it('counts a window past its reset as refilled', () => {
    expect(
      windowLeft(
        { utilization: 100, resets_at: at(NOW - 1), capacity_usd: 80 },
        NOW
      )
    ).toEqual({ left: 80, capacity: 80, source: 'window' })
  })

  it('falls back to Sub2API’s estimate, the cost over the whole reading', () => {
    expect(
      windowLeft(
        {
          utilization: 40,
          resets_at: at(NOW + HOUR),
          cost: 10,
          capacity_usd: undefined,
        },
        NOW
      )
    ).toEqual({ left: 15, capacity: 25, source: 'estimate' })
  })

  it('has no dollars without a measured capacity', () => {
    expect(
      windowLeft({ utilization: 10, resets_at: at(NOW + HOUR) }, NOW)
    ).toBeNull()
  })
})

describe('spendRate', () => {
  it('averages the open hour and the two before it, open hour pro rata', () => {
    const rate = spendRate(
      [hour(-3, 100), hour(-2, 10), hour(-1, 10), hour(0, 5)],
      'anthropic',
      NOW
    )
    // $25 over 2.5 hours; the hour before the three is left out.
    expect(rate).toBeCloseTo(10)
  })

  it('reads from the collector’s first hour when it started later', () => {
    expect(spendRate([hour(0, 6)], 'anthropic', NOW)).toBeCloseTo(12)
  })

  it('is unknown before any hour', () => {
    expect(spendRate([], 'anthropic', NOW)).toBeNull()
  })
})

describe('poolSummary', () => {
  it('sums measured dollars, counts blocks and finds the runway', () => {
    const accounts = [
      account({
        id: 1,
        concurrency: 5,
        five_hour: {
          utilization: 50,
          resets_at: at(NOW + 2 * HOUR),
          capacity_usd: 40,
        },
        today: {
          requests: 10,
          tokens: 0,
          cost: 7,
          user_cost: 6,
          upstream_errors: 1,
        },
      }),
      account({
        id: 2,
        concurrency: 5,
        five_hour: { utilization: 20, resets_at: at(NOW + HOUR) },
      }),
      account({
        id: 3,
        available: false,
        blocked: 'rate_limited',
        needs_reauth: true,
      }),
      account({ id: 4, platform: 'openai' }),
    ]
    const summary = poolSummary(
      accounts,
      [hour(-2, 5), hour(-1, 5), hour(0, 2.5)],
      'anthropic',
      NOW
    )
    expect(summary.total).toBe(3)
    expect(summary.available).toBe(2)
    expect(summary.slots).toBe(10)
    expect(summary.blocked).toEqual({ rate_limited: 1 })
    expect(summary.attention).toBe(1)
    expect(summary.measured).toBe(2)
    expect(summary.meanUsed).toBe(35)
    expect(summary.left).toBe(20)
    expect(summary.sized).toBe(1)
    expect(summary.rate).toBeCloseTo(5)
    // One of the two measured accounts is sized: no runway from half the pool.
    expect(summary.runway).toBeNull()
    // Account 2 resets sooner but has no measured size to give back.
    expect(summary.nextReset).toEqual({
      at: NOW + 2 * HOUR,
      regain: 20,
      name: '#1',
    })
    expect(summary.today).toEqual({ cost: 7, requests: 10, errors: 1 })
  })
})

describe('poolSummary runway', () => {
  it('reads the runway once every measured account is sized', () => {
    const summary = poolSummary(
      [
        account({
          id: 1,
          five_hour: {
            utilization: 50,
            resets_at: at(NOW + HOUR),
            capacity_usd: 40,
          },
        }),
        account({
          id: 2,
          five_hour: { utilization: 0, resets_at: null, capacity_usd: 20 },
        }),
      ],
      [hour(-2, 5), hour(-1, 5), hour(0, 2.5)],
      'anthropic',
      NOW
    )
    expect(summary.left).toBe(40)
    expect(summary.runway).toBeCloseTo(8)
  })
})

describe('upcomingResets', () => {
  it('lists used windows soonest first and skips unused or passed ones', () => {
    const rows = upcomingResets(
      [
        account({
          id: 1,
          five_hour: {
            utilization: 30,
            resets_at: at(NOW + 3 * HOUR),
            capacity_usd: 10,
          },
          seven_day: { utilization: 5, resets_at: at(NOW + 50 * HOUR) },
        }),
        account({
          id: 2,
          five_hour: { utilization: 60, resets_at: at(NOW + HOUR) },
        }),
        account({
          id: 3,
          five_hour: { utilization: 0, resets_at: at(NOW + HOUR) },
        }),
        account({
          id: 4,
          five_hour: { utilization: 90, resets_at: at(NOW - HOUR) },
        }),
      ],
      'anthropic',
      NOW
    )
    expect(rows.map((row) => [row.account.id, row.window])).toEqual([
      [2, 'five_hour'],
      [1, 'five_hour'],
      [1, 'seven_day'],
    ])
    expect(rows[0].regain).toBeNull()
    expect(rows[1].regain).toBeCloseTo(3)
  })
})

describe('dailyTotals', () => {
  it('adds accounts per day, oldest first, with the costliest named', () => {
    const days = dailyTotals(
      [
        account({
          id: 1,
          name: 'a',
          daily: [
            {
              date: '2026-12-08',
              requests: 3,
              tokens: 0,
              cost: 2,
              user_cost: 1,
            },
            {
              date: '2026-12-07',
              requests: 1,
              tokens: 0,
              cost: 1,
              user_cost: 1,
              upstream_errors: 2,
            },
          ],
        }),
        account({
          id: 2,
          name: 'b',
          daily: [
            {
              date: '2026-12-08',
              requests: 5,
              tokens: 0,
              cost: 6,
              user_cost: 4,
            },
          ],
        }),
      ],
      'anthropic'
    )
    expect(days.map((day) => day.date)).toEqual(['2026-12-07', '2026-12-08'])
    expect(days[1]).toMatchObject({ cost: 8, requests: 8, userCost: 5 })
    expect(days[1].accounts.map((row) => row.name)).toEqual(['b', 'a'])
    expect(days[0].errors).toBe(2)
  })
})

describe('hourPoints', () => {
  it('marks an hour the collector missed instead of drawing zero', () => {
    const points = hourPoints(
      [hour(-2, 4, 30), hour(0, 1, 20)],
      'anthropic',
      NOW,
      48
    )
    expect(points).toHaveLength(3)
    expect(points[1]).toMatchObject({ spend: null, left: null })
    expect(points[2]).toMatchObject({ spend: 1, left: 20 })
  })
})

describe('weeklyUnused', () => {
  it('subtracts what the account would draw before its weekly reset', () => {
    const rows = weeklyUnused(
      [
        account({
          id: 1,
          seven_day: {
            utilization: 50,
            resets_at: at(NOW + 10 * HOUR),
            capacity_usd: 400,
          },
          // $2/h over the last 2.5 hours.
          spend: [
            { hour: at(Date.UTC(2026, 11, 8, 8)), cost: 2 },
            { hour: at(Date.UTC(2026, 11, 8, 10)), cost: 3 },
          ],
        }),
        account({
          id: 2,
          seven_day: {
            utilization: 99,
            resets_at: at(NOW + 10 * HOUR),
            capacity_usd: 400,
          },
          spend: [{ hour: at(Date.UTC(2026, 11, 8, 8)), cost: 100 }],
        }),
      ],
      'anthropic',
      NOW
    )
    expect(rows).toHaveLength(1)
    expect(rows[0].account.id).toBe(1)
    expect(rows[0].rate).toBeCloseTo(2)
    expect(rows[0].unused).toBeCloseTo(200 - 20)
  })
})

describe('sortAccounts', () => {
  it('puts schedulable accounts first, then the lower priority number', () => {
    const sorted = sortAccounts(
      [
        account({ id: 1, priority: 5 }),
        account({ id: 2, priority: 1, available: false }),
        account({ id: 3, priority: 1 }),
      ],
      'schedule',
      'asc',
      NOW
    )
    expect(sorted.map((row) => row.id)).toEqual([3, 1, 2])
  })

  it('keeps accounts without the figure last in either direction', () => {
    const rows = [
      account({ id: 1 }),
      account({
        id: 2,
        today: { requests: 1, tokens: 0, cost: 3, user_cost: 3 },
      }),
      account({
        id: 3,
        today: { requests: 1, tokens: 0, cost: 9, user_cost: 9 },
      }),
    ]
    expect(sortAccounts(rows, 'today', 'desc', NOW).map((r) => r.id)).toEqual([
      3, 2, 1,
    ])
    expect(sortAccounts(rows, 'today', 'asc', NOW).map((r) => r.id)).toEqual([
      2, 3, 1,
    ])
  })
})
