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
import {
  parseInstant,
  type Sub2APIBlock,
  type Sub2APIHour,
  type Sub2APIQuotaAccount,
  type Sub2APIQuotaPlatform,
  type Sub2APIQuotaWindow,
} from './sub2api-quota'

const HOUR_MS = 3_600_000
/** The spend rate reads the open hour and the two before it. */
export const RATE_HOURS = 3

/** Where a window's size comes from. */
export type CapacitySource = 'window' | 'earlier' | 'estimate'

/**
 * What a whole window holds in logged cost: the size measured from the
 * utilization added in this window or the last, else the estimate Sub2API's
 * console shows, the window's cost over its whole reading. The estimate counts
 * use outside Sub2API as none, so it reads small when there was some.
 */
export function windowCapacity(
  window: Sub2APIQuotaWindow | null | undefined
): { capacity: number; source: CapacitySource } | null {
  if (!window) return null
  if (window.capacity_usd != null && window.capacity_usd > 0) {
    return {
      capacity: window.capacity_usd,
      source: window.capacity_source ?? 'window',
    }
  }
  if (window.cost != null && window.cost > 0 && window.utilization > 0) {
    return {
      capacity: (window.cost * 100) / window.utilization,
      source: 'estimate',
    }
  }
  return null
}

/** What a window still holds in logged cost, once its size is known. */
export function windowLeft(
  window: Sub2APIQuotaWindow | null | undefined,
  now: number
): { left: number; capacity: number; source: CapacitySource } | null {
  const sized = windowCapacity(window)
  if (!window || !sized) return null
  const { capacity, source } = sized
  const reset = parseInstant(window.resets_at)
  // A reading from before its reset: the window has refilled since.
  if (reset !== null && reset <= now) {
    return { left: capacity, capacity, source }
  }
  const left = (capacity * Math.max(0, 100 - window.utilization)) / 100
  return { left, capacity, source }
}

export type PoolSummary = {
  total: number
  available: number
  blocked: Partial<Record<Sub2APIBlock, number>>
  /** Accounts Sub2API says need signing in again or are banned. */
  attention: number
  /** Accounts with a five-hour reading, and their mean utilization. */
  measured: number
  meanUsed: number | null
  /** Five-hour dollars left on the accounts whose capacity is measured. */
  left: number
  capacity: number
  sized: number
  /** Of the sized accounts, those sized by Sub2API's estimate alone. */
  estimated: number
  weekLeft: number
  weekCapacity: number
  weekSized: number
  weekMeasured: number
  /** Concurrency of the schedulable accounts. */
  slots: number
  /** Logged cost per hour over the open hour and the two before; null before any hour. */
  rate: number | null
  /**
   * Hours the five-hour quota left lasts at that rate; null at no spend or
   * while any measured account has no size.
   */
  runway: number | null
  nextReset: { at: number; regain: number; name: string } | null
  today: { cost: number; requests: number; errors: number | null } | null
}

export function accountName(account: Sub2APIQuotaAccount): string {
  return account.name?.trim() || `#${account.id}`
}

/** Sub2API logged cost per hour over the latest hours, open hour pro rata. */
export function spendRate(
  hours: Sub2APIHour[] | null | undefined,
  platform: Sub2APIQuotaPlatform,
  now: number
): number | null {
  const open = Math.floor(now / HOUR_MS) * HOUR_MS
  const from = open - (RATE_HOURS - 1) * HOUR_MS
  let spend = 0
  let first: number | null = null
  for (const row of hours ?? []) {
    if (row.platform !== platform) continue
    const hour = parseInstant(row.hour)
    if (hour === null || hour < from || hour > open) continue
    spend += row.spend
    first = first === null ? hour : Math.min(first, hour)
  }
  if (first === null) return null
  // Read from the earliest hour on record; in the collector's first hour,
  // which began before its first collection, the rate reads low.
  const elapsed = (now - first) / HOUR_MS
  return elapsed > 0.25 ? spend / elapsed : null
}

export function poolSummary(
  accounts: Sub2APIQuotaAccount[],
  hours: Sub2APIHour[] | null | undefined,
  platform: Sub2APIQuotaPlatform,
  now: number
): PoolSummary {
  const summary: PoolSummary = {
    total: 0,
    available: 0,
    blocked: {},
    attention: 0,
    measured: 0,
    meanUsed: null,
    left: 0,
    capacity: 0,
    sized: 0,
    estimated: 0,
    weekLeft: 0,
    weekCapacity: 0,
    weekSized: 0,
    weekMeasured: 0,
    slots: 0,
    rate: null,
    runway: null,
    nextReset: null,
    today: null,
  }
  let used = 0
  for (const account of accounts) {
    if (account.platform !== platform) continue
    summary.total += 1
    if (account.available) {
      summary.available += 1
      summary.slots += account.concurrency ?? 0
    } else if (account.blocked) {
      summary.blocked[account.blocked] =
        (summary.blocked[account.blocked] ?? 0) + 1
    }
    if (account.needs_reauth || account.banned) summary.attention += 1
    const five = account.five_hour
    if (five) {
      summary.measured += 1
      used += five.utilization
      const left = windowLeft(five, now)
      if (left) {
        summary.left += left.left
        summary.capacity += left.capacity
        summary.sized += 1
        if (left.source === 'estimate') summary.estimated += 1
        const reset = parseInstant(five.resets_at)
        const regain = left.capacity - left.left
        if (
          reset !== null &&
          reset > now &&
          regain > 0 &&
          (summary.nextReset === null || reset < summary.nextReset.at)
        ) {
          summary.nextReset = { at: reset, regain, name: accountName(account) }
        }
      }
    }
    if (account.seven_day) {
      summary.weekMeasured += 1
      const left = windowLeft(account.seven_day, now)
      if (left) {
        summary.weekLeft += left.left
        summary.weekCapacity += left.capacity
        summary.weekSized += 1
      }
    }
    if (account.today) {
      const today = summary.today ?? { cost: 0, requests: 0, errors: null }
      today.cost += account.today.cost
      today.requests += account.today.requests
      if (account.today.upstream_errors != null) {
        today.errors = (today.errors ?? 0) + account.today.upstream_errors
      }
      summary.today = today
    }
  }
  if (summary.measured > 0) summary.meanUsed = used / summary.measured
  summary.rate = spendRate(hours, platform, now)
  // The rate is the whole pool's; dollars left on part of it would read
  // a runway far too short.
  const allSized = summary.sized > 0 && summary.sized === summary.measured
  if (summary.rate !== null && summary.rate > 0 && allSized) {
    summary.runway = summary.left / summary.rate
  }
  return summary
}

export type ResetRow = {
  account: Sub2APIQuotaAccount
  window: 'five_hour' | 'seven_day'
  at: number
  /** Dollars the reset gives back; null when the capacity is not measured. */
  regain: number | null
  utilization: number
}

/** The coming resets of windows with use in them, soonest first. */
export function upcomingResets(
  accounts: Sub2APIQuotaAccount[],
  platform: Sub2APIQuotaPlatform,
  now: number
): ResetRow[] {
  const rows: ResetRow[] = []
  for (const account of accounts) {
    if (account.platform !== platform) continue
    for (const key of ['five_hour', 'seven_day'] as const) {
      const window = account[key]
      const at = parseInstant(window?.resets_at)
      if (!window || at === null || at <= now || window.utilization <= 0) {
        continue
      }
      const left = windowLeft(window, now)
      rows.push({
        account,
        window: key,
        at,
        regain: left ? left.capacity - left.left : null,
        utilization: window.utilization,
      })
    }
  }
  return rows.sort((a, b) => a.at - b.at)
}

export type DayTotal = {
  date: string
  cost: number
  userCost: number
  requests: number
  errors: number
  /** Each account's cost that day, largest first. */
  accounts: { name: string; cost: number }[]
}

/** The pool's logged use per Sub2API day, oldest first. */
export function dailyTotals(
  accounts: Sub2APIQuotaAccount[],
  platform: Sub2APIQuotaPlatform
): DayTotal[] {
  const days = new Map<string, DayTotal>()
  for (const account of accounts) {
    if (account.platform !== platform) continue
    for (const day of account.daily ?? []) {
      if (!day.date) continue
      const total = days.get(day.date) ?? {
        date: day.date,
        cost: 0,
        userCost: 0,
        requests: 0,
        errors: 0,
        accounts: [],
      }
      total.cost += day.cost
      total.userCost += day.user_cost
      total.requests += day.requests
      total.errors += day.upstream_errors ?? 0
      if (day.cost > 0) {
        total.accounts.push({ name: accountName(account), cost: day.cost })
      }
      days.set(day.date, total)
    }
  }
  return [...days.values()]
    .map((day) => ({
      ...day,
      accounts: day.accounts.sort((a, b) => b.cost - a.cost),
    }))
    .sort((a, b) => a.date.localeCompare(b.date))
}

export type HourPoint = {
  hour: number
  /** Null for an hour the collector did not run. */
  spend: number | null
  left: number | null
  sized: number
}

/** The latest count hours, oldest first, from the collector's first hour on. */
export function hourPoints(
  hours: Sub2APIHour[] | null | undefined,
  platform: Sub2APIQuotaPlatform,
  now: number,
  count: number
): HourPoint[] {
  const byHour = new Map<number, Sub2APIHour>()
  let first: number | null = null
  for (const row of hours ?? []) {
    if (row.platform !== platform) continue
    const hour = parseInstant(row.hour)
    if (hour === null) continue
    byHour.set(hour, row)
    first = first === null ? hour : Math.min(first, hour)
  }
  if (first === null) return []
  const open = Math.floor(now / HOUR_MS) * HOUR_MS
  const start = Math.max(first, open - (count - 1) * HOUR_MS)
  const points: HourPoint[] = []
  for (let hour = start; hour <= open; hour += HOUR_MS) {
    const row = byHour.get(hour)
    points.push({
      hour,
      spend: row ? row.spend : null,
      left: row && row.left_accounts > 0 ? row.left_usd : null,
      sized: row?.left_accounts ?? 0,
    })
  }
  return points
}

/** An account's logged cost per hour over its last day of buckets. */
export function accountRate(
  account: Sub2APIQuotaAccount,
  now: number
): number | null {
  const buckets = account.spend ?? []
  if (buckets.length === 0) return null
  let first = now
  let spend = 0
  for (const bucket of buckets) {
    const hour = parseInstant(bucket.hour)
    if (hour === null || now - hour > 24 * HOUR_MS) continue
    first = Math.min(first, hour)
    spend += bucket.cost
  }
  const elapsed = (now - first) / HOUR_MS
  return elapsed > 0.25 ? spend / elapsed : null
}

export type UnusedRow = {
  account: Sub2APIQuotaAccount
  left: number
  hours: number
  /** Logged cost per hour the account has been drawing. */
  rate: number
  /** What would remain at the reset at that rate. */
  unused: number
}

/**
 * Weekly quota that lapses unused at the present pace: the dollars left
 * minus what the account's last day of use would draw before the reset.
 */
export function weeklyUnused(
  accounts: Sub2APIQuotaAccount[],
  platform: Sub2APIQuotaPlatform,
  now: number
): UnusedRow[] {
  const rows: UnusedRow[] = []
  for (const account of accounts) {
    if (account.platform !== platform) continue
    const week = account.seven_day
    const left = windowLeft(week, now)
    const reset = parseInstant(week?.resets_at)
    if (!left || reset === null || reset <= now) continue
    const hours = (reset - now) / HOUR_MS
    const rate = accountRate(account, now) ?? 0
    const unused = Math.max(0, left.left - rate * hours)
    if (unused > 0) rows.push({ account, left: left.left, hours, rate, unused })
  }
  return rows.sort((a, b) => b.unused - a.unused)
}

export type AccountSort =
  | 'schedule'
  | 'name'
  | 'left'
  | 'used'
  | 'reset'
  | 'week'
  | 'today'
  | 'fortnight'
  | 'errors'

function fortnightCost(account: Sub2APIQuotaAccount): number {
  return (account.daily ?? []).reduce((sum, day) => sum + day.cost, 0)
}

/**
 * The value an account sorts by; null sorts last either way. Schedule order
 * mirrors Sub2API's: schedulable first, then the lower priority number.
 */
export function accountSortValue(
  account: Sub2APIQuotaAccount,
  key: AccountSort,
  now: number
): number | string | null {
  switch (key) {
    case 'schedule':
      return (account.available ? 0 : 1e9) + (account.priority ?? 0)
    case 'name':
      return accountName(account).toLowerCase()
    case 'left':
      return windowLeft(account.five_hour, now)?.left ?? null
    case 'used':
      return account.five_hour?.utilization ?? null
    case 'reset':
      return parseInstant(account.five_hour?.resets_at)
    case 'week':
      return account.seven_day?.utilization ?? null
    case 'today':
      return account.today?.cost ?? null
    case 'fortnight':
      return account.daily ? fortnightCost(account) : null
    case 'errors':
      return account.today?.upstream_errors ?? null
  }
}

export function sortAccounts(
  accounts: Sub2APIQuotaAccount[],
  key: AccountSort,
  dir: 'asc' | 'desc',
  now: number
): Sub2APIQuotaAccount[] {
  const sign = dir === 'asc' ? 1 : -1
  return [...accounts].sort((a, b) => {
    const x = accountSortValue(a, key, now)
    const y = accountSortValue(b, key, now)
    if (x === null || y === null) {
      if (x === y) return a.id - b.id
      return x === null ? 1 : -1
    }
    const order =
      typeof x === 'string' || typeof y === 'string'
        ? String(x).localeCompare(String(y))
        : x - y
    return order === 0 ? a.id - b.id : sign * order
  })
}
