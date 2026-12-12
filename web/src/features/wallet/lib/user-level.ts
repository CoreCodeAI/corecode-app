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
