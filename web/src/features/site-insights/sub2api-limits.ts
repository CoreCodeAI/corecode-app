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
import { useTranslation } from 'react-i18next'

import { api } from '@/lib/api'
import { createServerError } from '@/lib/server-error-message'

import type { ApiResponse } from '../wallet/types'
import { useInsightsFormat } from './lib'
import {
  parseInstant,
  type Sub2APIQuotaAccount,
  type Sub2APIQuotaPlatform,
  type Sub2APIQuotaWindow,
} from './sub2api-quota'

export const SUB2API_LIMITS_KEY = ['site-insights', 'sub2api-limits']

export type LimitWindow = '5h' | '7d'
export const LIMIT_WINDOWS: LimitWindow[] = ['5h', '7d']

/** Percent of a window used, from which Sub2API draws an account's limit. */
export type LimitRange = { min: number; max: number }

/** Limits by window; null inherits. */
export type WindowLimits = Record<LimitWindow, LimitRange | null>

/** The largest concurrency limit Sub2API accepts. */
export const MAX_CONCURRENCY = 1000

/**
 * The limits set for a platform's accounts or on one account. A null
 * concurrency follows the default; without one, accounts keep their numbers.
 */
export type LimitSettings = {
  limits: WindowLimits
  concurrency: number | null
}

/**
 * Where a limit in force was set: on the account or for its platform, as a
 * range for the window or as Sub2API's single percentage for every window.
 */
type LimitSource = 'account' | 'account_fixed' | 'platform' | 'platform_fixed'

export type EffectiveLimit = LimitRange & {
  /** This window's draw; null until the account has an open window. */
  percent: number | null
  source: LimitSource
}

export type PlatformLimits = LimitSettings & {
  platform: string
  /** Applies to a window without a limit of its own. */
  fallback_percent: number
}

export type AccountLimits = LimitSettings & {
  id: number
  platform: string
  effective: Record<LimitWindow, EffectiveLimit | null>
  /** The concurrency in force; 0 is no limit. */
  effective_concurrency: number
}

export type Sub2APILimits = {
  platforms: PlatformLimits[]
  accounts: AccountLimits[]
}

/** What the limits dialog edits: a platform's defaults, or one account. */
export type LimitTarget =
  | { platform: Sub2APIQuotaPlatform }
  | { account: Sub2APIQuotaAccount }

/** The limit a platform's accounts follow for one window. */
export function defaultLimit(
  platform: PlatformLimits | undefined,
  window: LimitWindow
): LimitRange {
  const fallback = platform?.fallback_percent ?? 100
  return platform?.limits[window] ?? { min: fallback, max: fallback }
}

/** A limit as text: one percentage, a range, or no limit at 100%. */
export function useLimitText() {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  return (range: LimitRange) => {
    if (range.min >= 100) return t('No limit')
    if (range.min === range.max) return fmt.pct(range.min / 100)
    return `${fmt.pct(range.min / 100)}–${fmt.pct(range.max / 100)}`
  }
}

/** The range two typed bounds describe, or null when they describe none. */
export function parseLimitRange(min: string, max: string): LimitRange | null {
  if (![min, max].every((value) => /^\d{1,3}$/.test(value.trim()))) return null
  const range = { min: Number(min), max: Number(max) }
  return range.min >= 1 && range.min <= range.max && range.max <= 100
    ? range
    : null
}

/** The concurrency a typed number sets, or null when it sets none. */
export function parseConcurrency(value: string): number | null {
  if (!/^\d{1,4}$/.test(value.trim())) return null
  const concurrency = Number(value)
  return concurrency >= 1 && concurrency <= MAX_CONCURRENCY ? concurrency : null
}

/** How many accounts leave each concurrency for the new one. */
export function concurrencyChanges(
  accounts: AccountLimits[],
  concurrency: number
): { from: number; count: number }[] {
  const counts = new Map<number, number>()
  for (const { effective_concurrency: from } of accounts) {
    if (from !== concurrency) counts.set(from, (counts.get(from) ?? 0) + 1)
  }
  return [...counts]
    .map(([from, count]) => ({ from, count }))
    .sort((a, b) => b.count - a.count || a.from - b.from)
}

function windowReading(
  account: Sub2APIQuotaAccount,
  window: LimitWindow
): Sub2APIQuotaWindow | null {
  return window === '5h' ? account.five_hour : account.seven_day
}

/**
 * The accounts taking traffic now that have used at least the range's lower
 * bound of their open window: Sub2API can stop them as soon as it is saved.
 */
export function accountsPastLimit(
  accounts: Sub2APIQuotaAccount[],
  window: LimitWindow,
  range: LimitRange,
  now: number
): Sub2APIQuotaAccount[] {
  if (range.min >= 100) return []
  return accounts.filter((account) => {
    const reading = windowReading(account, window)
    const reset = parseInstant(reading?.resets_at)
    return (
      account.available &&
      reading !== null &&
      reset !== null &&
      reset > now &&
      reading.utilization >= range.min
    )
  })
}

export async function getSub2APILimits(): Promise<Sub2APILimits> {
  const res = await api.get<ApiResponse<Sub2APILimits>>(
    '/api/site-insights/sub2api-limits'
  )
  if (!res.data.success || res.data.data === undefined) {
    throw createServerError(res.data, 'Failed to load site insights')
  }
  return res.data.data
}

export async function saveSub2APILimits(
  target: LimitTarget,
  settings: LimitSettings
): Promise<Sub2APILimits> {
  const path =
    'account' in target
      ? `accounts/${target.account.id}`
      : `platforms/${target.platform}`
  const res = await api.put<ApiResponse<Sub2APILimits>>(
    `/api/site-insights/sub2api-limits/${path}`,
    settings
  )
  if (!res.data.success || res.data.data === undefined) {
    throw createServerError(res.data, 'Failed to save')
  }
  return res.data.data
}
