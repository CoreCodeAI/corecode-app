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

import { useTranslation } from 'react-i18next'

import {
  Carousel,
  CarouselContent,
  CarouselItem,
  CarouselNext,
  CarouselPrevious,
  useCarousel,
} from '@/components/ui/carousel'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampRelative } from '@/lib/format'

import { latestRuns, PELICAN_CARD_STYLE, successCount } from '../lib/format'
import type { PelicanGroup, PelicanRun } from '../types'
import { RunCard } from './run-card'
import { RunStrip } from './run-strip'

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
        <Carousel
          aria-label={props.group.name}
          opts={{ align: 'start', dragFree: true, containScroll: 'trimSnaps' }}
        >
          <CarouselContent>
            {shown.map((run) => (
              <CarouselItem
                key={`${props.group.slug}-${run.at}`}
                style={PELICAN_CARD_STYLE}
              >
                <RunCard
                  slug={props.group.slug}
                  model={run.model ?? props.group.model}
                  run={run}
                  onSelect={props.onSelect}
                />
              </CarouselItem>
            ))}
          </CarouselContent>
          <RowArrows />
        </Carousel>
      )}
    </section>
  )
}

/** Previous/next buttons over the row, each shown only while it can move. */
function RowArrows() {
  const { canScrollPrev, canScrollNext } = useCarousel()
  return (
    <>
      {canScrollPrev ? (
        <CarouselPrevious className='left-2 z-20 shadow-sm' />
      ) : null}
      {canScrollNext ? (
        <CarouselNext className='right-2 z-20 shadow-sm' />
      ) : null}
    </>
  )
}
