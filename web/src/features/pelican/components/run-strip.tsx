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

import { useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { cn } from '@/lib/utils'

import { formatRunTime, stripSlots } from '../lib/format'
import type { PelicanRun } from '../types'

/**
 * Two days of runs as thin slots, oldest first and right-aligned to now.
 * Uses a roving tab stop so the whole strip is one stop in the tab order.
 */
export function RunStrip(props: {
  runs: PelicanRun[]
  label: string
  onSelect: (run: PelicanRun) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const slots = useMemo(() => stripSlots(props.runs), [props.runs])
  const buttons = useRef(new Map<number, HTMLButtonElement>())
  const [active, setActive] = useState(-1)

  const runSlots = slots.flatMap((run, index) => (run ? [{ run, index }] : []))
  const current = slots[active] ? active : (runSlots.at(-1)?.index ?? -1)

  const focusSlot = (index: number) => {
    setActive(index)
    buttons.current.get(index)?.focus()
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const position = runSlots.findIndex((slot) => slot.index === current)
    if (position < 0) return
    let next = position
    if (event.key === 'ArrowLeft') {
      next = Math.max(0, position - 1)
    } else if (event.key === 'ArrowRight') {
      next = Math.min(runSlots.length - 1, position + 1)
    } else if (event.key === 'Home') {
      next = 0
    } else if (event.key === 'End') {
      next = runSlots.length - 1
    } else {
      return
    }
    event.preventDefault()
    const target = runSlots[next]
    if (target) {
      focusSlot(target.index)
    }
  }

  if (props.runs.length === 0) {
    return <p className='text-muted-foreground text-xs'>{t('No run yet')}</p>
  }

  return (
    <div
      role='group'
      aria-label={props.label}
      onKeyDown={handleKeyDown}
      className='flex h-6 items-stretch gap-[2px]'
    >
      {slots.map((run, index) =>
        run ? (
          <button
            // oxlint-disable-next-line react/no-array-index-key -- Fixed 96-slot strip; the slot position is the stable identity.
            key={`${run.at}-${index}`}
            ref={(node) => {
              if (node) {
                buttons.current.set(index, node)
              } else {
                buttons.current.delete(index)
              }
            }}
            type='button'
            tabIndex={index === current ? 0 : -1}
            aria-label={`${formatRunTime(run.at, locale)} · ${
              run.ok ? t('Succeeded') : t('Failed')
            }`}
            title={`${formatRunTime(run.at, locale)} · ${
              run.ok ? t('Succeeded') : t('Failed')
            }`}
            onClick={() => {
              setActive(index)
              props.onSelect(run)
            }}
            className={cn(
              'focus-visible:ring-ring min-w-0 flex-1 rounded-[2px] focus-visible:ring-2 focus-visible:outline-none',
              run.ok ? 'bg-success' : 'bg-destructive'
            )}
          />
        ) : (
          <span
            // oxlint-disable-next-line react/no-array-index-key -- Fixed 96-slot strip; the slot position is the stable identity.
            key={`empty-${index}`}
            aria-hidden
            className='bg-muted-foreground/20 min-w-0 flex-1 rounded-[2px]'
          />
        )
      )}
    </div>
  )
}
