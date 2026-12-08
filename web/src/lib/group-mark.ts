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
 * CoreCode fork: groups the console calls out. A marked group carries a small
 * label before its name, and a leading group lists ahead of every other group
 * wherever the console lists groups.
 */

/** The self-hosted Claude pool: full-strength accounts we run ourselves. */
export const SELF_HOSTED_CLAUDE_GROUP = 'Claude 满血自建号池（仅限 CC）'

export type GroupMarkKind = 'full'

const GROUP_MARKS: Record<string, GroupMarkKind> = {
  [SELF_HOSTED_CLAUDE_GROUP]: 'full',
}

// `auto` routes across the other groups, so it stays ahead of them all.
const LEADING_GROUPS = ['auto', SELF_HOSTED_CLAUDE_GROUP]

/** The mark a group carries, if any. */
export function groupMark(group?: string | null): GroupMarkKind | undefined {
  return group ? GROUP_MARKS[group.trim()] : undefined
}

/** A leading group's place in the lead; -1 for every other group. */
export function leadingGroupRank(group: string): number {
  return LEADING_GROUPS.indexOf(group.trim())
}

/**
 * The items with leading groups moved to the front, in LEADING_GROUPS order.
 * Every other item keeps its place relative to the rest.
 */
export function leadGroups<T>(
  items: readonly T[],
  nameOf: (item: T) => string
): T[] {
  const lead: { item: T; rank: number }[] = []
  const rest: T[] = []
  for (const item of items) {
    const rank = leadingGroupRank(nameOf(item))
    if (rank === -1) rest.push(item)
    else lead.push({ item, rank })
  }
  if (lead.length === 0) return [...items]
  lead.sort((a, b) => a.rank - b.rank)
  return [...lead.map((entry) => entry.item), ...rest]
}
