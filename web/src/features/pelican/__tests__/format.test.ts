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
  PELICAN_LATEST_RUNS,
  PELICAN_STRIP_SLOTS,
  formatRunDate,
  formatSeconds,
  latestRuns,
  stripSlots,
  successCount,
} from '../lib/format'
import type { PelicanRun } from '../types'

function makeRun(at: number, ok = true): PelicanRun {
  return {
    at,
    ok,
    out: null,
    reasoning: null,
    s: null,
    ttft: null,
    finish: null,
    file: null,
    bytes: null,
    error: null,
  }
}

describe('latestRuns', () => {
  it('returns the newest runs first', () => {
    const runs = [makeRun(1), makeRun(2), makeRun(3)]
    expect(latestRuns(runs).map((run) => run.at)).toEqual([3, 2, 1])
  })

  it('keeps only the latest window', () => {
    const runs = Array.from({ length: 25 }, (_, index) => makeRun(index))
    const latest = latestRuns(runs)
    expect(latest).toHaveLength(PELICAN_LATEST_RUNS)
    expect(latest[0].at).toBe(24)
    expect(latest.at(-1)?.at).toBe(5)
  })

  it('handles no runs', () => {
    expect(latestRuns([])).toEqual([])
  })
})

describe('stripSlots', () => {
  it('always pads to the full strip and right-aligns the runs', () => {
    const slots = stripSlots([makeRun(1), makeRun(2)])
    expect(slots).toHaveLength(PELICAN_STRIP_SLOTS)
    expect(slots.slice(0, -2).every((slot) => slot === null)).toBe(true)
    expect(slots.at(-2)?.at).toBe(1)
    expect(slots.at(-1)?.at).toBe(2)
  })

  it('drops the oldest runs beyond the strip', () => {
    const runs = Array.from({ length: 100 }, (_, index) => makeRun(index))
    const slots = stripSlots(runs)
    expect(slots).toHaveLength(PELICAN_STRIP_SLOTS)
    expect(slots[0]?.at).toBe(4)
    expect(slots.at(-1)?.at).toBe(99)
  })

  it('is all empty without runs', () => {
    expect(stripSlots([]).every((slot) => slot === null)).toBe(true)
  })
})

describe('successCount', () => {
  it('counts only successful runs', () => {
    expect(successCount([makeRun(1), makeRun(2, false), makeRun(3)])).toBe(2)
    expect(successCount([])).toBe(0)
  })
})

describe('formatSeconds', () => {
  it('renders a narrow second unit', () => {
    expect(formatSeconds(92.9, 'en-US')).toBe('92.9s')
  })

  it('uses a dash when the duration is unknown', () => {
    expect(formatSeconds(null, 'en-US')).toBe('-')
    expect(formatSeconds(undefined, 'en-US')).toBe('-')
  })
})

describe('formatRunDate', () => {
  it('includes the full date of the run', () => {
    const at = Date.UTC(2026, 10, 30, 8, 30, 0) / 1000
    expect(formatRunDate(at, 'en-US')).toContain('2026')
  })
})
