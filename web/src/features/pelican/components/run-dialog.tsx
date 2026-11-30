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

import { Dialog } from '@/components/dialog'
import { toIntlLocale } from '@/i18n/languages'
import { formatBytes, formatNumber } from '@/lib/format'

import { getPelicanRun, pelicanRunQueryKey } from '../api'
import { formatRunDate, formatRunTime, formatSeconds } from '../lib/format'
import type { PelicanRun } from '../types'
import { ArtworkFrame } from './artwork-frame'

/** Enlarged drawing with the facts of the run that produced it. */
export function RunDialog(props: {
  open: boolean
  onOpenChange: (open: boolean) => void
  slug: string
  groupName: string
  model: string
  run: PelicanRun | null
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const file = props.run?.file ?? null
  const artwork = useQuery({
    queryKey: pelicanRunQueryKey(props.slug, file ?? ''),
    queryFn: () => getPelicanRun(props.slug, file ?? ''),
    enabled: props.open && file !== null,
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: 30 * 60_000,
    retry: 1,
  })

  const run = props.run
  if (run === null) {
    return null
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={`${props.groupName} · ${formatRunTime(run.at, locale)}`}
      description={props.model}
      contentClassName='sm:max-w-3xl'
    >
      <div className='flex flex-col gap-4'>
        {file === null ? (
          <p className='text-muted-foreground rounded-lg border border-dashed p-6 text-center text-sm'>
            {t('No artwork was saved for this run.')}
          </p>
        ) : (
          <ArtworkFrame
            html={artwork.data}
            error={artwork.isError}
            label={t('Pelican drawing')}
            className='rounded-lg'
          />
        )}
        <dl className='grid grid-cols-2 gap-x-4 gap-y-2 text-sm sm:grid-cols-3'>
          <Fact label={t('Started at')} value={formatRunDate(run.at, locale)} />
          <Fact
            label={t('Status')}
            value={run.ok ? t('Succeeded') : t('Failed')}
          />
          <Fact label={t('Duration')} value={formatSeconds(run.s, locale)} />
          <Fact
            label={t('Time to first token')}
            value={formatSeconds(run.ttft, locale)}
          />
          <Fact
            label={t('Output tokens')}
            value={formatNumber(run.out, locale)}
          />
          <Fact
            label={t('Reasoning tokens')}
            value={formatNumber(run.reasoning, locale)}
          />
          <Fact label={t('Finish reason')} value={run.finish ?? '-'} />
          <Fact
            label={t('File size')}
            value={run.bytes === null ? '-' : formatBytes(run.bytes, locale)}
          />
        </dl>
        {run.error === null ? null : (
          <p className='text-destructive text-sm break-words'>{run.error}</p>
        )}
      </div>
    </Dialog>
  )
}

function Fact(props: { label: string; value: string }) {
  return (
    <div className='flex min-w-0 flex-col gap-0.5'>
      <dt className='text-muted-foreground text-xs'>{props.label}</dt>
      <dd className='font-medium break-words'>{props.value}</dd>
    </div>
  )
}
