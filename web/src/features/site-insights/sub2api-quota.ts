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
}

export type Sub2APIQuotaAccount = {
  id: number
  platform: Sub2APIQuotaPlatform
  available: boolean
  /** The latest read failed; the windows below are the last successful read. */
  read_failed?: boolean
  sampled_at: string | null
  five_hour: Sub2APIQuotaWindow | null
  seven_day: Sub2APIQuotaWindow | null
}

export type Sub2APISnapshot = {
  collected_at: string
  accounts: Sub2APIQuotaAccount[]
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
