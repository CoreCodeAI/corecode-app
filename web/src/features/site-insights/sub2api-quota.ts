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
import { api } from '@/lib/api'
import { createServerError } from '@/lib/server-error-message'

import type { ApiResponse } from '../wallet/types'

/** How often the open account pool re-reads the latest snapshot. */
export const SUB2API_QUOTA_REFRESH_MS = 30_000
/** A snapshot not collected for this long is stale. */
export const SUB2API_SNAPSHOT_STALE_MS = 10 * 60_000
/** An account reading not sampled for this long, or with no timestamp, is old. */
export const SUB2API_OBSERVATION_STALE_MS = 15 * 60_000

export type Sub2APIQuotaPlatform = 'anthropic' | 'openai'

export type Sub2APIQuotaWindow = {
  /** The share of the window already used, in percent. */
  utilization: number
  resets_at: string | null
  /** What Sub2API logged in the window so far; needs accounts.stats.read. */
  cost?: number
  requests?: number
  /**
   * What the whole window holds in logged cost: measured in this window, or
   * carried from the account's last window until this one measures its own.
   */
  capacity_usd?: number
  capacity_source?: 'window' | 'earlier'
}

/** Why an account takes no traffic; absent when it is schedulable. */
export type Sub2APIBlock =
  | 'error'
  | 'disabled'
  | 'unschedulable'
  | 'expired'
  | 'rate_limited'
  | 'overloaded'
  | 'cooling'

export type Sub2APIDay = {
  date?: string
  requests: number
  tokens: number
  cost: number
  user_cost: number
  upstream_errors?: number
}

export type Sub2APIQuotaAccount = {
  id: number
  /** Older snapshots carry no name or settings. */
  name?: string
  platform: Sub2APIQuotaPlatform
  type?: string
  available: boolean
  blocked?: Sub2APIBlock
  blocked_until?: string
  concurrency?: number
  /** Sub2API's live in-flight count when the inventory was collected. */
  current_concurrency?: number
  priority?: number
  group_ids?: number[]
  /** The latest read failed; the windows below are the last successful read. */
  read_failed?: boolean
  sampled_at: string | null
  five_hour: Sub2APIQuotaWindow | null
  seven_day: Sub2APIQuotaWindow | null
  seven_day_fable?: Sub2APIQuotaWindow | null
  seven_day_sonnet?: Sub2APIQuotaWindow | null
  needs_reauth?: boolean
  banned?: boolean
  /** Sub2API's today and last two weeks, oldest first; need accounts.stats.read. */
  today?: Sub2APIDay
  daily?: Sub2APIDay[]
  /** Logged cost per hour over the last day. */
  spend?: { hour: string; cost: number }[]
}

export type Sub2APIGroup = {
  id: number
  name: string
  platform: string
  concurrency_used?: number
  concurrency_max?: number
}

/** One platform's hour: cost added, and five-hour quota left at its end. */
export type Sub2APIHour = {
  hour: string
  platform: Sub2APIQuotaPlatform
  spend: number
  left_usd: number
  /** Accounts with a measured capacity, which left_usd sums. */
  left_accounts: number
  available: number
  accounts: number
}

/** An optional read the credential could not make. */
export type Sub2APIMissing = 'stats' | 'groups'

export type Sub2APISnapshot = {
  collected_at: string
  accounts: Sub2APIQuotaAccount[]
  groups?: Sub2APIGroup[] | null
  missing?: Sub2APIMissing[] | null
  hours?: Sub2APIHour[] | null
}

export type Sub2APIQuotaView = {
  configured: boolean
  failed: boolean
  snapshot: Sub2APISnapshot | null
}

export type Sub2APIQuotaCounts = {
  total: number
  available: number
  /** Accounts with at least one window measured. */
  measured: number
}

/** An ISO instant as epoch milliseconds, or null when absent or malformed. */
export function parseInstant(value: string | null | undefined): number | null {
  if (!value) return null
  const instant = Date.parse(value)
  return Number.isNaN(instant) ? null : instant
}

export function isSnapshotStale(collectedAt: string, now: number): boolean {
  const collected = parseInstant(collectedAt)
  return collected === null || now - collected > SUB2API_SNAPSHOT_STALE_MS
}

export function isObservationStale(
  sampledAt: string | null,
  now: number
): boolean {
  const sampled = parseInstant(sampledAt)
  return sampled === null || now - sampled > SUB2API_OBSERVATION_STALE_MS
}

/** A reading from before its window reset, or older than the sample window. */
export function isWindowOld(
  window: Sub2APIQuotaWindow,
  sampledAt: string | null,
  now: number
): boolean {
  const reset = parseInstant(window.resets_at)
  return isObservationStale(sampledAt, now) || (reset !== null && reset <= now)
}

export function quotaCounts(
  accounts: Sub2APIQuotaAccount[],
  platform: Sub2APIQuotaPlatform
): Sub2APIQuotaCounts {
  let total = 0
  let available = 0
  let measured = 0
  for (const account of accounts) {
    if (account.platform !== platform) continue
    total += 1
    if (account.available) available += 1
    if (account.five_hour !== null || account.seven_day !== null) measured += 1
  }
  return { total, available, measured }
}

export async function getSub2APIQuota(): Promise<Sub2APIQuotaView> {
  const res = await api.get<ApiResponse<Sub2APIQuotaView>>(
    '/api/site-insights/sub2api-quota'
  )
  if (!res.data.success || res.data.data === undefined) {
    throw createServerError(res.data, 'Failed to load site insights')
  }
  return res.data.data
}
