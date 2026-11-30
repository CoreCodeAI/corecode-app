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

import type { CSSProperties } from 'react'

import type { PelicanRun } from '../types'

/** Slots in the success strip: two days of half-hourly runs. */
export const PELICAN_STRIP_SLOTS = 96

/** How many of the newest runs a group shows as cards. */
export const PELICAN_LATEST_RUNS = 20

/**
 * Width of one card in a group's row: most of a phone screen, so the next card
 * peeks in, and at most 22rem on wider screens. Inline, so the row adds no
 * classes to the stylesheet every console page loads.
 */
export const PELICAN_CARD_STYLE: CSSProperties = {
  flexBasis: 'min(80%, 22rem)',
}

/** Newest run first, limited to the latest window. */
export function latestRuns(runs: PelicanRun[]): PelicanRun[] {
  return runs.slice(-PELICAN_LATEST_RUNS).reverse()
}

/**
 * Oldest-first strip slots right-aligned to now, so the right edge is the
 * most recent run. A `null` slot means no run was stored for that period.
 */
export function stripSlots(runs: PelicanRun[]): (PelicanRun | null)[] {
  const recent = runs.slice(-PELICAN_STRIP_SLOTS)
  const empty: null[] = Array.from(
    { length: PELICAN_STRIP_SLOTS - recent.length },
    () => null
  )
  return [...empty, ...recent]
}

export function successCount(runs: PelicanRun[]): number {
  let count = 0
  for (const run of runs) {
    if (run.ok) {
      count += 1
    }
  }
  return count
}

/** Seconds with a narrow unit, e.g. `92.9s`; a dash when unknown. */
export function formatSeconds(
  value: number | null | undefined,
  locale: Intl.LocalesArgument
): string {
  if (value == null || Number.isNaN(value)) {
    return '-'
  }
  return Intl.NumberFormat(locale, {
    style: 'unit',
    unit: 'second',
    unitDisplay: 'narrow',
    maximumFractionDigits: 1,
  }).format(value)
}

/** Local month, day, hour and minute of a run. */
export function formatRunTime(
  at: number,
  locale: Intl.LocalesArgument
): string {
  return Intl.DateTimeFormat(locale, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(at * 1000))
}

/** Local date and time with seconds, for the enlarged view. */
export function formatRunDate(
  at: number,
  locale: Intl.LocalesArgument
): string {
  return Intl.DateTimeFormat(locale, {
    dateStyle: 'medium',
    timeStyle: 'medium',
  }).format(new Date(at * 1000))
}
