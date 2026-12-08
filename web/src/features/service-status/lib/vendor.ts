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
 * CoreCode fork: the vendor behind each status group, for the card's logo
 * and the page's platform filter.
 */
import { leadingGroupRank } from '@/lib/group-mark'
import { resolveModelProvider } from '@/lib/model-provider'

import type { StatusGroup } from '../types'

export type GroupVendor = ReturnType<typeof resolveModelProvider>

/**
 * The busiest model names the vendor; a group with no traffic falls back to
 * its own name, such as WAN3.0.
 */
export function groupVendor(
  group: Pick<StatusGroup, 'name' | 'model'>
): GroupVendor {
  return (
    resolveModelProvider(group.model ?? '') ?? resolveModelProvider(group.name)
  )
}

/** The key of a group's vendor in the filter; '' for no known vendor. */
export function groupVendorKey(
  group: Pick<StatusGroup, 'name' | 'model'>
): string {
  return groupVendor(group)?.name ?? ''
}

/**
 * The page lists vendors in this order: Claude, GPT, Grok, DeepSeek, Zhipu,
 * then Seedance.
 * Other known vendors follow, and groups of no known vendor come last.
 */
const VENDOR_ORDER = [
  'Anthropic',
  'OpenAI',
  'xAI',
  'DeepSeek',
  'Zhipu',
  'ByteDance',
]

function vendorRank(key: string): number {
  if (!key) return VENDOR_ORDER.length + 1
  const rank = VENDOR_ORDER.indexOf(key)
  return rank === -1 ? VENDOR_ORDER.length : rank
}

/**
 * The groups in vendor order, with leading groups (lib/group-mark) first;
 * the other groups of one vendor keep their order.
 */
export function sortGroupsByVendor<
  T extends Pick<StatusGroup, 'name' | 'model'>,
>(groups: readonly T[]): T[] {
  return groups
    .map((group, index) => ({
      group,
      index,
      lead: leadingGroupRank(group.name),
      rank: vendorRank(groupVendorKey(group)),
    }))
    .sort(
      (a, b) =>
        (a.lead === -1 ? Number.MAX_VALUE : a.lead) -
          (b.lead === -1 ? Number.MAX_VALUE : b.lead) ||
        a.rank - b.rank ||
        a.index - b.index
    )
    .map((item) => item.group)
}

export type VendorCount = {
  /** The vendor's name, or '' for groups no rule recognizes. */
  key: string
  icon: string | null
  count: number
}

/**
 * Each vendor with its number of groups, in vendor order; vendors outside
 * that order follow, the largest first. Groups of no known vendor come last.
 */
export function vendorCounts(
  groups: readonly Pick<StatusGroup, 'name' | 'model'>[]
): VendorCount[] {
  const counts = new Map<string, VendorCount>()
  for (const group of groups) {
    const vendor = groupVendor(group)
    const key = vendor?.name ?? ''
    const entry = counts.get(key)
    if (entry) entry.count += 1
    else counts.set(key, { key, icon: vendor?.icon ?? null, count: 1 })
  }
  return [...counts.values()].sort(
    (a, b) => vendorRank(a.key) - vendorRank(b.key) || b.count - a.count
  )
}
