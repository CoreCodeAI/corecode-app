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
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampRelative } from '@/lib/format'

import { useDragScroll } from '../hooks/use-drag-scroll'
import { latestRuns, PELICAN_CARD_STYLE, successCount } from '../lib/format'
import type { PelicanGroup, PelicanRun } from '../types'
import { RunCard } from './run-card'
import { RunStrip } from './run-strip'

/**
 * The row scrolls natively, so trackpads, touch and shift+wheel move it; the
 * 8px padding keeps the cards' hover shadow from being clipped. Inline, so the
 * row adds no classes to the stylesheet every console page loads.
 */
const ROW_STYLE: CSSProperties = {
  margin: '-8px',
  padding: '8px',
  cursor: 'grab',
  userSelect: 'none',
  overscrollBehaviorX: 'contain',
  scrollbarWidth: 'thin',
}

/**
 * One group's header, history strip and its latest drawings, newest first in
 * one row that drags or scrolls sideways.
 */
export function GroupSection(props: {
  group: PelicanGroup
  updated: number
  onSelect: (run: PelicanRun) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const shown = latestRuns(props.group.runs)
  const total = props.group.runs.length
  const updated =
    props.updated > 0
      ? formatTimestampRelative(props.updated, 'seconds', locale)
      : '-'

  return (
    <section className='flex flex-col gap-3'>
      <div className='flex flex-col gap-1.5'>
        <div className='flex flex-wrap items-baseline gap-x-2 gap-y-1'>
          <h2 className='text-base font-semibold'>{props.group.name}</h2>
          <span className='text-muted-foreground text-xs font-medium'>
            {props.group.model}
          </span>
          <p className='text-muted-foreground text-xs'>
            {t('{{count}} items', {
              count: formatNumber(shown.length, locale),
            })}{' '}
            · {t('Updated {{time}}', { time: updated })}
          </p>
        </div>
        <RunStrip
          runs={props.group.runs}
          label={t('Run history')}
          onSelect={props.onSelect}
        />
        {total === 0 ? (
          <p className='text-muted-foreground text-xs'>
            {t(
              'No runs yet. The first drawing appears after the next scheduled test.'
            )}
          </p>
        ) : (
          <p className='text-muted-foreground text-xs'>
            {t('{{ok}} of the last {{total}} runs succeeded', {
              ok: formatNumber(successCount(props.group.runs), locale),
              total: formatNumber(total, locale),
            })}
          </p>
        )}
      </div>
      {shown.length === 0 ? null : (
        <DrawingRow
          group={props.group}
          runs={shown}
          onSelect={props.onSelect}
        />
      )}
    </section>
  )
}

/** The latest drawings in one row that drags sideways. */
function DrawingRow(props: {
  group: PelicanGroup
  runs: PelicanRun[]
  onSelect: (run: PelicanRun) => void
}) {
  const ref = useDragScroll<HTMLDivElement>()
  return (
    <div
      ref={ref}
      role='region'
      aria-label={props.group.name}
      tabIndex={0}
      className='flex gap-4 overflow-x-auto'
      style={ROW_STYLE}
    >
      {props.runs.map((run) => (
        <div
          key={`${props.group.slug}-${run.at}`}
          className='shrink-0'
          style={PELICAN_CARD_STYLE}
        >
          <RunCard
            slug={props.group.slug}
            model={run.model ?? props.group.model}
            run={run}
            onSelect={props.onSelect}
          />
        </div>
      ))}
    </div>
  )
}
