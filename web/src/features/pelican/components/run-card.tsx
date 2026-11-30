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

import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { Card, CardContent } from '@/components/ui/card'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { getPelicanRun, pelicanRunQueryKey } from '../api'
import { useInView } from '../hooks/use-in-view'
import { formatRunTime, formatSeconds } from '../lib/format'
import type { PelicanRun } from '../types'
import { ArtworkFrame } from './artwork-frame'

/** One drawing card; its answer is fetched only once the card is near view. */
export function RunCard(props: {
  slug: string
  model: string
  run: PelicanRun
  onSelect: (run: PelicanRun) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { ref, inView } = useInView<HTMLDivElement>()
  const file = props.run.file
  const artwork = useQuery({
    queryKey: pelicanRunQueryKey(props.slug, file ?? ''),
    queryFn: () => getPelicanRun(props.slug, file ?? ''),
    enabled: inView && file !== null,
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: 30 * 60_000,
    retry: 1,
  })
  const time = formatRunTime(props.run.at, locale)

  return (
    <Card className='hover:ring-foreground/20 relative h-full gap-0 overflow-hidden py-0 transition-shadow'>
      <button
        type='button'
        onClick={() => props.onSelect(props.run)}
        aria-label={t('Open the drawing from {{time}}', { time })}
        className='focus-visible:ring-ring absolute inset-0 z-10 rounded-xl focus-visible:ring-2 focus-visible:outline-none focus-visible:ring-inset'
        // The row it sits in drags sideways, so show the row's grab cursor.
        style={{ cursor: 'inherit' }}
      />
      <div ref={ref}>
        <ArtworkFrame
          html={artwork.data}
          error={artwork.isError}
          label={t('Pelican drawing')}
        />
      </div>
      <CardContent className='flex flex-col gap-1 px-3 pt-3 pb-3'>
        <div className='flex items-center justify-between gap-2'>
          <span className='truncate text-xs font-medium'>{props.model}</span>
          {props.run.ok ? null : (
            <span className='bg-destructive/10 text-destructive rounded-full px-1.5 py-0.5 text-[10px] font-medium'>
              {t('Failed')}
            </span>
          )}
        </div>
        <div className='text-muted-foreground flex flex-wrap items-center gap-x-1.5 text-[11px] tabular-nums'>
          <span>{time}</span>
          <span aria-hidden>·</span>
          <span>{formatSeconds(props.run.s, locale)}</span>
          {props.run.out === null ? null : (
            <>
              <span aria-hidden>·</span>
              <span>
                {t('{{count}} tokens', {
                  count: formatNumber(props.run.out, locale),
                })}
              </span>
            </>
          )}
        </div>
        {props.run.error === null ? null : (
          <p
            className='text-destructive line-clamp-2 text-[11px]'
            title={props.run.error}
          >
            {props.run.error}
          </p>
        )}
      </CardContent>
    </Card>
  )
}
