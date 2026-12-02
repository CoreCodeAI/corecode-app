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

import type { ApiResponse } from './types'

// Kept apart from ./api, which the API keys page loads, so recording offline
// payments adds nothing to a core page's first load.

/** The bonus an offline payment of `amount` whole quota dollars earns. */
export interface OfflineTopUpQuote {
  user_id: number
  amount: number
  /** The user's contract rate, a fraction. */
  contract_rate: number
  /** The site's tier for this amount, a fraction. */
  site_rate: number
  /** The higher of the two, which the bonus uses. */
  rate: number
  /** Whole quota dollars credited on top of `amount`. */
  bonus: number
}

/**
 * An offline payment exactly as the `admin.user.topup.offline` proof binds
 * it: the request must carry the same fields the proof was issued for.
 */
export interface OfflineTopUpPayment {
  user_id: number
  /** Money received, in the payment currency. */
  money: number
  amount: number
  bonus: number
  paid_at: number
  /** True only when the quota was already added by hand. */
  backfill: boolean
}

export async function getOfflineTopUpQuote(
  userId: number,
  amount: number
): Promise<OfflineTopUpQuote> {
  const res = await api.get<ApiResponse<OfflineTopUpQuote>>(
    '/api/user/topup/offline/quote',
    { params: { user_id: userId, amount } }
  )
  if (!res.data.success || !res.data.data) {
    throw createServerError(res.data, 'Failed to load')
  }
  return res.data.data
}

/**
 * Records the payment as a paid order. The proof is single-use, so the
 * request is never replayed by the auth-refresh interceptor.
 */
export async function recordOfflineTopUp(
  payment: OfflineTopUpPayment,
  proofToken: string
): Promise<void> {
  const res = await api.post<ApiResponse<unknown>>(
    '/api/user/topup/offline',
    payment,
    {
      headers: { 'X-Security-Proof': proofToken },
      singleUseAuthorization: true,
    }
  )
  if (!res.data.success) {
    throw createServerError(res.data, 'Failed to record the offline order')
  }
}
