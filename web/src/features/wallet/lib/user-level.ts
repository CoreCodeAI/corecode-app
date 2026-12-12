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
import type { UserLevelInfo } from '../types'

export type UserLevel = UserLevelInfo['levels'][number]

/** Levels in ascending order of the amount they need. */
export function sortedUserLevels(info: UserLevelInfo | undefined): UserLevel[] {
  return [...(info?.levels ?? [])].sort((a, b) => a.min_paid - b.min_paid)
}

/** The highest level the paid total reaches, or null below the first. */
export function currentUserLevel(
  info: UserLevelInfo | undefined
): UserLevel | null {
  let current: UserLevel | null = null
  for (const level of sortedUserLevels(info)) {
    if (info && info.paid_total >= level.min_paid) current = level
  }
  return current
}

/** The next level above the paid total, with what is left to pay. */
export function nextUserLevel(
  info: UserLevelInfo | undefined
): (UserLevel & { remaining: number }) | null {
  if (!info) return null
  const next = sortedUserLevels(info).find(
    (level) => level.min_paid > info.paid_total
  )
  return next
    ? { ...next, remaining: Math.max(next.min_paid - info.paid_total, 0) }
    : null
}

/** A level's discount as a percentage, such as "5%" for a 0.95 ratio. */
export function userLevelDiscount(ratio: number): string {
  const percent = Math.round((1 - ratio) * 1000) / 10
  return `${percent}%`
}

/**
 * How far along the level track the paid total is, from 0 to 1. Each level
 * owns an equal column with its mark at the column's centre, so a ladder from
 * ¥5,000 to ¥1,000,000 still shows movement between the low levels; the top
 * level fills the whole track.
 */
export function userLevelTrackProgress(
  info: UserLevelInfo | undefined
): number {
  const levels = sortedUserLevels(info)
  if (!info || levels.length === 0) return 0
  const mark = (index: number) => (index + 0.5) / levels.length
  let start = 0
  for (const [index, level] of levels.entries()) {
    if (info.paid_total < level.min_paid) {
      const within = Math.max(
        (info.paid_total - start) / (level.min_paid - start),
        0
      )
      const from = index === 0 ? 0 : mark(index - 1)
      return from + (mark(index) - from) * within
    }
    start = level.min_paid
  }
  return 1
}

/**
 * The level a customer would reach by paying `amount` more, when it is above
 * their current one; otherwise null.
 */
export function userLevelAfterPaying(
  info: UserLevelInfo | undefined,
  amount: number
): UserLevel | null {
  if (!info) return null
  const now = currentUserLevel(info)
  const after = currentUserLevel({
    ...info,
    paid_total: info.paid_total + amount,
  })
  return after && after.name !== now?.name ? after : null
}
