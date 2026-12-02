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

import type {
  CampaignLink,
  CampaignLinkInput,
  CampaignLinkStats,
  CampaignLinksPage,
  CampaignStatsDays,
} from './types'

type Envelope<T> = { success: boolean; message?: string; data?: T }

export const CAMPAIGN_LINKS_KEY = ['campaign-links'] as const

export async function getCampaignLinks(): Promise<CampaignLinksPage> {
  const res = await api.get<Envelope<CampaignLinksPage>>('/api/campaign-links')
  if (!res.data.success || !res.data.data) {
    throw createServerError(res.data, 'Failed to load promotion links')
  }
  return res.data.data
}

export async function createCampaignLink(
  input: CampaignLinkInput
): Promise<CampaignLink> {
  const res = await api.post<Envelope<CampaignLink>>(
    '/api/campaign-links',
    input,
    { skipErrorHandler: true }
  )
  if (!res.data.success || !res.data.data) {
    throw createServerError(res.data, 'Failed to create the link')
  }
  return res.data.data
}

export async function setCampaignLinkArchived(
  id: number,
  archived: boolean
): Promise<CampaignLink> {
  const res = await api.put<Envelope<CampaignLink>>(
    `/api/campaign-links/${id}/archived`,
    { archived },
    { skipErrorHandler: true }
  )
  if (!res.data.success || !res.data.data) {
    throw createServerError(res.data, 'Failed to update the link')
  }
  return res.data.data
}

export async function getCampaignLinkStats(
  days: CampaignStatsDays
): Promise<CampaignLinkStats> {
  const res = await api.get<Envelope<CampaignLinkStats>>(
    '/api/campaign-links/stats',
    { params: { days } }
  )
  if (!res.data.success || !res.data.data) {
    throw createServerError(res.data, 'Failed to load promotion link figures')
  }
  return res.data.data
}
