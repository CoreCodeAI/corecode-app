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

import { beforeLogs, hourBars } from '../analysis'
import {
  hourStart,
  loggedDays,
  previousBeforeLogs,
  previousRange,
  rangeHours,
  rangeReachesBeforeLogs,
  rangeSpan,
  rangeStart,
  type InsightsRangeInfo,
} from '../lib'

const HOUR = 3600
const DAY = 86400
// 2027-01-15 00:00 UTC, then 18:20:34 that day, the time a page is read.
const MIDNIGHT = 1_799_971_200
const NOW = MIDNIGHT + 18 * HOUR + 1234

function range(start: number, end: number, days: number): InsightsRangeInfo {
  return { start, end, days, hourly: days <= 3 }
}

describe('whole-hour ranges', () => {
  it('floors the top of a range of days to the hour it starts in', () => {
    // Two days back from 18:20:34 is 18:20:34 two days before; its hour is 18:00.
    expect(rangeStart(NOW, 2)).toBe(MIDNIGHT - 2 * DAY + 18 * HOUR)
    expect(hourStart(NOW)).toBe(MIDNIGHT + 18 * HOUR)
    // A range that starts exactly on the hour is unchanged.
    expect(rangeStart(MIDNIGHT + 18 * HOUR, 7)).toBe(
      MIDNIGHT - 7 * DAY + 18 * HOUR
    )
  })

  it('counts a range in whole days and its hours, the first one included', () => {
    const current = range(rangeStart(NOW, 2), NOW, 2)
    expect(rangeSpan(current)).toBe(2 * DAY)
    // The first hour, 47 closed hours and the hour still filling.
    expect(rangeHours(current)).toBe(49)
  })

  it('ends the previous period where the range starts, with the same span', () => {
    const current = range(rangeStart(NOW, 2), NOW, 2)
    const previous = previousRange(current)
    expect(previous.end_time).toBe(current.start)
    expect(current.start - previous.start_time).toBe(2 * DAY)
  })
})

describe('today', () => {
  it("starts at the viewer's midnight, not 24 hours back", () => {
    expect(rangeStart(NOW, 1, false, 0)).toBe(MIDNIGHT)
    // At UTC+8, 18:20 UTC is 02:20 the next day, which began at 16:00 UTC.
    expect(rangeStart(NOW, 1, false, 8 * HOUR)).toBe(MIDNIGHT + 16 * HOUR)
    // At UTC-5, it is 13:20 the same day, which began at 05:00 UTC.
    expect(rangeStart(NOW, 1, false, -5 * HOUR)).toBe(MIDNIGHT + 5 * HOUR)
    // Midnight itself starts a new day.
    expect(rangeStart(MIDNIGHT, 1, false, 0)).toBe(MIDNIGHT)
  })

  it('holds the hours from midnight through the one now is in', () => {
    expect(rangeHours(range(MIDNIGHT, NOW, 1))).toBe(19)
    expect(rangeHours(range(MIDNIGHT, MIDNIGHT + 300, 1))).toBe(1)
  })

  it('compares with yesterday up to the same time', () => {
    const previous = previousRange(range(MIDNIGHT, NOW, 1))
    expect(previous).toEqual({
      start_time: MIDNIGHT - DAY,
      end_time: NOW - DAY,
    })
    expect(rangeSpan({ days: 1 })).toBe(DAY)
  })
})

describe('the last 24 hours', () => {
  it('starts 24 hours back at the top of its hour, whatever the offset', () => {
    expect(rangeStart(NOW, 1, true, 0)).toBe(MIDNIGHT - DAY + 18 * HOUR)
    expect(rangeStart(NOW, 1, true, 8 * HOUR)).toBe(MIDNIGHT - DAY + 18 * HOUR)
  })

  it('compares with the 24 hours before it, sharing no hour', () => {
    const start = rangeStart(NOW, 1, true, 0)
    const current = range(start, NOW, 1)
    expect(rangeHours(current)).toBe(25)
    expect(previousRange(current)).toEqual({
      start_time: start - DAY,
      end_time: start,
    })
  })
})

describe('logs that begin partway through the range', () => {
  const start = MIDNIGHT - DAY
  const end = MIDNIGHT + 18 * HOUR

  it('says a range reaches before the logs only when it starts before them', () => {
    expect(rangeReachesBeforeLogs({ start }, start + HOUR)).toBe(true)
    expect(rangeReachesBeforeLogs({ start }, start)).toBe(false)
    expect(rangeReachesBeforeLogs({ start }, null)).toBe(false)
    // Zero means the log table is empty, so nothing is before the logs.
    expect(rangeReachesBeforeLogs({ start }, 0)).toBe(false)
  })

  it('says the previous period has no data when the logs begin inside it or after its start', () => {
    const current = range(start, end, 1)
    // The previous period is [start - DAY, start): logs from its start on are whole.
    expect(previousBeforeLogs(current, start - DAY - 1)).toBe(false)
    expect(previousBeforeLogs(current, start - DAY)).toBe(false)
    // Logs beginning partway through the previous period leave it partly empty.
    expect(previousBeforeLogs(current, start - 5 * HOUR)).toBe(true)
    expect(previousBeforeLogs(current, start)).toBe(true)
    expect(previousBeforeLogs(current, undefined)).toBe(false)
    expect(previousBeforeLogs(current, 0)).toBe(false)
  })

  it('counts the days that have logs, a day the logs begin in included', () => {
    const current = range(start, end, 1)
    expect(loggedDays(current, null)).toBe(1)
    // Logs begin at 05:00 of the second day, so that day and the last have logs.
    expect(loggedDays(range(0, 3 * DAY, 3), DAY + 5 * HOUR)).toBe(2)
    expect(loggedDays(range(0, 3 * DAY, 3), 2 * DAY + 1)).toBe(1)
    expect(loggedDays(range(0, 3 * DAY, 3), 3 * DAY)).toBe(0)
    expect(loggedDays(range(0, 3 * DAY, 3), 0)).toBe(3)
  })

  it('marks a bucket missing only when it ends by the logs', () => {
    expect(beforeLogs(0, HOUR, HOUR)).toBe(true)
    expect(beforeLogs(0, HOUR, HOUR - 1)).toBe(false)
    expect(beforeLogs(0, HOUR, 0)).toBe(false)
    expect(beforeLogs(0, HOUR, undefined)).toBe(false)
  })
})

describe('hour bars before the logs', () => {
  const axis = { title: () => 'hour', axis: () => undefined }
  const rows = [{ hour: 0 }, { hour: HOUR }, { hour: 2 * HOUR }]

  it('draws an hour before the logs as missing, and the open hour as faded', () => {
    const bars = hourBars(
      rows,
      2 * HOUR + 1800,
      () => ({ values: [1] }),
      axis,
      HOUR + 1
    )
    expect(bars.map((bar) => bar.missing)).toEqual([true, false, false])
    expect(bars.map((bar) => bar.faded)).toEqual([false, false, true])
  })

  it('marks nothing without logs_since', () => {
    const bars = hourBars(rows, 3 * HOUR, () => ({ values: [1] }), axis)
    expect(bars.map((bar) => bar.missing)).toEqual([false, false, false])
  })
})
