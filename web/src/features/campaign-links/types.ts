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
export type CampaignVocabularyEntry = {
  value: string
  label: string
  default_medium?: string
}

export type CampaignLink = {
  id: number
  slug: string
  source: string
  medium: string
  campaign: string
  content: string
  term: string
  target_path: string
  note: string
  created_by: number
  created_at: number
  /** Unix seconds; 0 while the link is active. */
  archived_at: number
}

export type CampaignLinksPage = {
  links: CampaignLink[]
  sources: CampaignVocabularyEntry[]
  media: CampaignVocabularyEntry[]
  target_paths: string[]
  campaigns: string[]
}

export type CampaignLinkInput = {
  slug: string
  source: string
  medium: string
  campaign: string
  content: string
  term: string
  target_path: string
  note: string
}

export type CampaignTouchFigures = {
  registered: number
  paid: number
  paid_amount: number
}

export type CampaignStatsRow = {
  key: string
  first: CampaignTouchFigures
  last: CampaignTouchFigures
}

export type CampaignLinkStats = {
  since: number
  registered: number
  /** Keyed by the link's id, as a string. */
  by_link: CampaignStatsRow[]
  by_campaign: CampaignStatsRow[]
  by_source: CampaignStatsRow[]
}

export type CampaignStatsDays = 7 | 30 | 90 | 0
export type CampaignTouch = 'first' | 'last'
