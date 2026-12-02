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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { formatPaymentMoney } from '@/features/wallet/lib/format'
import { toIntlLocale } from '@/i18n/languages'

import { getCampaignLinkStats } from '../api'
import type {
  CampaignLink,
  CampaignStatsDays,
  CampaignStatsRow,
  CampaignTouch,
  CampaignVocabularyEntry,
} from '../types'

const WINDOWS: CampaignStatsDays[] = [7, 30, 90, 0]

function StatsTable(props: {
  title: string
  keyLabel: string
  rows: CampaignStatsRow[]
  touch: CampaignTouch
  label: (key: string) => string
}) {
  const { t, i18n } = useTranslation()
  const number = new Intl.NumberFormat(
    toIntlLocale(i18n.resolvedLanguage || i18n.language)
  )
  return (
    <div className='flex flex-col gap-2'>
      <h3 className='text-sm font-medium'>{props.title}</h3>
      {props.rows.length === 0 ? (
        <p className='text-muted-foreground text-sm'>{t('No sign-ups yet')}</p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{props.keyLabel}</TableHead>
              <TableHead className='text-right'>{t('Registered')}</TableHead>
              <TableHead className='text-right'>{t('Has paid')}</TableHead>
              <TableHead className='text-right'>{t('Paid amount')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {props.rows.map((row) => {
              const figures = row[props.touch]
              return (
                <TableRow key={row.key}>
                  <TableCell className='font-mono'>
                    {props.label(row.key)}
                  </TableCell>
                  <TableCell className='text-right'>
                    {number.format(figures.registered)}
                  </TableCell>
                  <TableCell className='text-right'>
                    {number.format(figures.paid)}
                  </TableCell>
                  <TableCell className='text-right'>
                    {formatPaymentMoney(figures.paid_amount)}
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      )}
    </div>
  )
}

/** Sign-ups and payments by link, campaign and source, by first or last touch. Root only. */
export function LinkStats(props: {
  links: CampaignLink[]
  sources: CampaignVocabularyEntry[]
}) {
  const { t, i18n } = useTranslation()
  const [days, setDays] = useState<CampaignStatsDays>(30)
  const [touch, setTouch] = useState<CampaignTouch>('first')
  const stats = useQuery({
    queryKey: ['campaign-links', 'stats', days],
    queryFn: () => getCampaignLinkStats(days),
    placeholderData: (previous) => previous,
  })
  const number = new Intl.NumberFormat(
    toIntlLocale(i18n.resolvedLanguage || i18n.language)
  )
  const slugs = new Map(props.links.map((link) => [String(link.id), link.slug]))
  const sourceLabels = new Map(
    props.sources.map((entry) => [entry.value, entry.label])
  )
  const sourceLabel = (key: string) => {
    if (key === 'direct') return t('Direct')
    if (key === 'unknown') return t('Unknown')
    if (key === 'referral') return t('Referral')
    const label = sourceLabels.get(key)
    return label ? `${label} (${key})` : key
  }
  const windowLabel = (value: CampaignStatsDays) =>
    value === 0 ? t('All time') : t('{{count}} days', { count: value })
  const data = stats.data

  return (
    <div className='flex flex-col gap-4'>
      <div className='flex flex-wrap items-center gap-3'>
        <ToggleGroup
          variant='outline'
          size='sm'
          aria-label={t('Sign-up window')}
          value={[String(days)]}
          onValueChange={(value: string[]) => {
            const next = value.at(-1)
            if (next !== undefined) setDays(Number(next) as CampaignStatsDays)
          }}
        >
          {WINDOWS.map((value) => (
            <ToggleGroupItem key={value} value={String(value)}>
              {windowLabel(value)}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
        <ToggleGroup
          variant='outline'
          size='sm'
          aria-label={t('Touch')}
          value={[touch]}
          onValueChange={(value: string[]) => {
            const next = value.at(-1) as CampaignTouch | undefined
            if (next) setTouch(next)
          }}
        >
          <ToggleGroupItem value='first'>{t('First touch')}</ToggleGroupItem>
          <ToggleGroupItem value='last'>{t('Last touch')}</ToggleGroupItem>
        </ToggleGroup>
        {data && (
          <span className='text-muted-foreground text-sm'>
            {t('Accounts created in the window: {{count}}', {
              count: number.format(data.registered),
            })}
          </span>
        )}
      </div>
      <p className='text-muted-foreground text-xs'>
        {t(
          'First touch is what first brought a visitor; last touch is what they came through just before signing up. They answer different questions, so never add them together. Accounts from before the first-touch cookie (2026-11-30) report as unknown. Paid amounts follow each account up to now.'
        )}
      </p>
      {data ? (
        <div className='flex flex-col gap-6'>
          <StatsTable
            title={t('By link')}
            keyLabel={t('Short name')}
            rows={data.by_link}
            touch={touch}
            label={(key) => `/c/${slugs.get(key) ?? key}`}
          />
          <StatsTable
            title={t('By campaign')}
            keyLabel={t('Campaign')}
            rows={data.by_campaign}
            touch={touch}
            label={(key) => key}
          />
          <StatsTable
            title={t('By source')}
            keyLabel={t('Source')}
            rows={data.by_source}
            touch={touch}
            label={sourceLabel}
          />
        </div>
      ) : (
        <p
          className={
            stats.isError
              ? 'text-destructive text-sm'
              : 'text-muted-foreground text-sm'
          }
        >
          {stats.isError ? t('Could not be read') : t('Loading...')}
        </p>
      )}
    </div>
  )
}
