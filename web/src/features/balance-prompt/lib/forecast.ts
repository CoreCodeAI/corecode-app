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
 * CoreCode fork: when a heavy customer's balance is close enough to running
 * out that a dialog may interrupt them.
 */
import {
  estimateRunwayDays,
  type DailySpend,
} from '@/features/dashboard/lib/customer-overview'

export const LOW_HOURS = 24
export const URGENT_HOURS = 3
/** Daily spend from which the prompt applies; the sidebar warns everyone. */
export const MIN_DAILY_USD = 20
/** The least time between two showings of one level. */
const REPEAT_MS = 24 * 60 * 60 * 1000
/** Days the usual daily spend is averaged over, as in the overview. */
const AVERAGE_DAYS = 7

export type BalanceLevel = 'low' | 'urgent'

export type BalanceForecast = {
  level: BalanceLevel
  hours: number
  dailyQuota: number
}

/**
 * How long `available` lasts, or null when there is nothing to warn about.
 * The pace is the largest of the usual day, yesterday and today so far, so a
 * burst counts at once.
 */
export function forecastBalance(input: {
  available: number
  daily: readonly DailySpend[]
  minDailyQuota: number
}): BalanceForecast | null {
  const { available } = input
  if (available <= 0) return null
  const runway = estimateRunwayDays(available, input.daily.slice(-AVERAGE_DAYS))
  if (runway === null) return null
  const dailyQuota = Math.max(
    available / runway,
    ...input.daily.slice(-2).map((day) => day.quota)
  )
  if (dailyQuota < input.minDailyQuota) return null
  const hours = (available / dailyQuota) * 24
  if (hours >= LOW_HOURS) return null
  return { level: hours < URGENT_HOURS ? 'urgent' : 'low', hours, dailyQuota }
}

/** When each level was last shown, in milliseconds. */
export type ShownAt = Record<BalanceLevel, number>

/** localStorage key under which one account's last showings are kept. */
export function balancePromptKey(userId: number): string {
  return `corecode:balance-prompt:${userId}`
}

function readStored(userId: number): Partial<ShownAt> {
  try {
    const value: unknown = JSON.parse(
      window.localStorage.getItem(balancePromptKey(userId)) ?? '{}'
    )
    return value !== null && typeof value === 'object' ? value : {}
  } catch {
    return {}
  }
}

/**
 * The last showings: this visit's, which hold when storage is blocked, or a
 * later one another tab stored.
 */
export function lastShown(userId: number, visit: ShownAt): ShownAt {
  const stored = readStored(userId)
  return {
    low: Math.max(visit.low, Number(stored.low) || 0),
    urgent: Math.max(visit.urgent, Number(stored.urgent) || 0),
  }
}

export function isPromptDue(
  shown: ShownAt,
  level: BalanceLevel,
  now: number
): boolean {
  return now - shown[level] >= REPEAT_MS
}

/**
 * Record a showing and return the updated times. An urgent one counts for
 * `low` too, so a small top-up right after it does not bring the milder
 * dialog.
 */
export function recordPromptShown(
  userId: number,
  shown: ShownAt,
  level: BalanceLevel,
  now: number
): ShownAt {
  const next = { low: now, urgent: level === 'urgent' ? now : shown.urgent }
  try {
    window.localStorage.setItem(balancePromptKey(userId), JSON.stringify(next))
  } catch {
    // Storage blocked: the caller keeps the times for this visit.
  }
  return next
}
