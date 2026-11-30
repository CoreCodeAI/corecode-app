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

import type { PelicanData } from './types'

type Envelope<T> = { success: boolean; message?: string; data?: T }

/** Shared cache entry for every group's drawing history. */
export const PELICAN_QUERY_KEY = ['pelican'] as const

/** Cache entry for one run's raw answer, reused by the enlarged view. */
export function pelicanRunQueryKey(slug: string, file: string) {
  return ['pelican', 'run', slug, file] as const
}

export async function getPelicanData(): Promise<PelicanData> {
  const res = await api.get<Envelope<PelicanData>>('/api/pelican')
  if (!res.data.success || !res.data.data) {
    throw createServerError(res.data, 'Failed to load the pelican test data')
  }
  return res.data.data
}

/**
 * Fetches one stored answer as raw text. The server already serves it as
 * `text/plain`, so the response never executes in this document.
 */
export async function getPelicanRun(
  slug: string,
  file: string
): Promise<string> {
  const res = await api.get<string>(
    `/api/pelican/runs/${encodeURIComponent(slug)}/${encodeURIComponent(file)}`,
    { responseType: 'text', skipErrorHandler: true }
  )
  return res.data
}
