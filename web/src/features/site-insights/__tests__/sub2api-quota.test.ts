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
  isObservationStale,
  isSnapshotStale,
  isWindowOld,
  parseInstant,
  quotaCounts,
  SUB2API_OBSERVATION_STALE_MS,
  SUB2API_SNAPSHOT_STALE_MS,
  type Sub2APIQuotaAccount,
} from '../sub2api-quota'

const NOW = Date.parse('2026-12-08T12:00:00Z')
const at = (offsetMs: number) => new Date(NOW + offsetMs).toISOString()

function account(
  overrides: Partial<Sub2APIQuotaAccount> = {}
): Sub2APIQuotaAccount {
  return {
    id: 1,
    platform: 'anthropic',
    available: true,
    sampled_at: at(-60_000),
    five_hour: { utilization: 10, resets_at: at(3_600_000) },
    seven_day: null,
    ...overrides,
  }
}

describe('parseInstant', () => {
  it('reads an ISO instant and rejects absent or malformed values', () => {
    expect(parseInstant(at(0))).toBe(NOW)
    expect(parseInstant(null)).toBeNull()
    expect(parseInstant(undefined)).toBeNull()
    expect(parseInstant('')).toBeNull()
    expect(parseInstant('not-a-date')).toBeNull()
  })
})

describe('isSnapshotStale', () => {
  it('marks a snapshot stale only after the collection window', () => {
    expect(isSnapshotStale(at(-SUB2API_SNAPSHOT_STALE_MS), NOW)).toBe(false)
    expect(isSnapshotStale(at(-SUB2API_SNAPSHOT_STALE_MS - 1), NOW)).toBe(true)
    expect(isSnapshotStale('not-a-date', NOW)).toBe(true)
  })
})

describe('isObservationStale', () => {
  it('marks a reading stale at the sample window or without a timestamp', () => {
    expect(isObservationStale(at(-SUB2API_OBSERVATION_STALE_MS), NOW)).toBe(
      false
    )
    expect(isObservationStale(at(-SUB2API_OBSERVATION_STALE_MS - 1), NOW)).toBe(
      true
    )
    expect(isObservationStale(null, NOW)).toBe(true)
  })
})

describe('isWindowOld', () => {
  it('marks a reading old when its reset passed or its sample is stale', () => {
    const recent = at(-60_000)
    expect(
      isWindowOld({ utilization: 10, resets_at: at(3_600_000) }, recent, NOW)
    ).toBe(false)
    expect(
      isWindowOld({ utilization: 10, resets_at: at(0) }, recent, NOW)
    ).toBe(true)
    expect(
      isWindowOld(
        { utilization: 10, resets_at: at(3_600_000) },
        at(-SUB2API_OBSERVATION_STALE_MS - 1),
        NOW
      )
    ).toBe(true)
    expect(
      isWindowOld({ utilization: 10, resets_at: at(3_600_000) }, null, NOW)
    ).toBe(true)
  })

  it('does not treat an unknown reset time as passed', () => {
    expect(
      isWindowOld({ utilization: 10, resets_at: null }, at(-60_000), NOW)
    ).toBe(false)
  })
})

describe('quotaCounts', () => {
  it('counts one platform without merging available or measured accounts', () => {
    const accounts = [
      account({ id: 1, five_hour: { utilization: 0, resets_at: null } }),
      account({ id: 2, available: false, five_hour: null, seven_day: null }),
      account({
        id: 3,
        read_failed: true,
        five_hour: null,
        seven_day: { utilization: 100, resets_at: null },
      }),
      account({ id: 4, platform: 'openai' }),
    ]
    expect(quotaCounts(accounts, 'anthropic')).toEqual({
      total: 3,
      available: 2,
      measured: 2,
    })
    expect(quotaCounts(accounts, 'openai')).toEqual({
      total: 1,
      available: 1,
      measured: 1,
    })
  })
})
