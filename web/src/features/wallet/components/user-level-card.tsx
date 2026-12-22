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
 * CoreCode: the customer's user level as the wallet's second headline: the
 * level and its discount, a track through every level filled to the paid
 * total, and what is left to pay for the next one.
 */
import { Check } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { sitePaymentCurrency } from '@/lib/currency'
import { formatCompactNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  currentUserLevel,
  formatPaymentMoney,
  nextUserLevel,
  sortedUserLevels,
  userLevelDiscount,
  userLevelTrackProgress,
} from '../lib'
import type { UserLevelInfo } from '../types'

export function UserLevelCard(props: {
  info: UserLevelInfo | undefined
  /** Scrolls to the top-up form; absent when the customer cannot pay */
  onTopUp?: () => void
}) {
  const { t } = useTranslation()
  const info = props.info
  const levels = sortedUserLevels(info)
  if (!info || levels.length === 0) return null
  const current = currentUserLevel(info)
  const next = nextUserLevel(info)
  const progress = userLevelTrackProgress(info)
  const summary = next
    ? t(
        'Paid {{paid}} in total. Top up {{remaining}} more to reach {{level}} and get {{discount}} off every model.',
        {
          paid: formatPaymentMoney(info.paid_total),
          remaining: formatPaymentMoney(next.remaining),
          level: next.name,
          discount: userLevelDiscount(next.ratio),
        }
      )
    : t('Paid {{paid}} in total. You are on the highest level.', {
        paid: formatPaymentMoney(info.paid_total),
      })

  return (
    <section
      aria-labelledby='wallet-user-level-title'
      className='bg-card grid gap-5 rounded-2xl border p-4 shadow-xs sm:p-5'
    >
      <div className='flex flex-wrap items-center justify-between gap-4'>
        <div className='flex min-w-0 items-center gap-4'>
          <div
            className={cn(
              'grid size-14 shrink-0 place-items-center rounded-2xl text-xl font-bold tracking-tight',
              current
                ? 'bg-primary text-primary-foreground'
                : 'bg-muted text-muted-foreground'
            )}
            aria-hidden
          >
            {current ? current.name : levels[0].name}
          </div>
          <div className='flex min-w-0 flex-col gap-1'>
            <h2
              id='wallet-user-level-title'
              className='text-muted-foreground font-sans text-sm font-medium tracking-normal'
            >
              {t('Member level')}
            </h2>
            <p className='text-lg leading-tight font-semibold'>
              {current
                ? `${current.name} · ${t('{{discount}} off every model', {
                    discount: userLevelDiscount(current.ratio),
                  })}`
                : t('No level yet')}
            </p>
            <p className='text-muted-foreground text-xs'>{summary}</p>
          </div>
        </div>
        {next && props.onTopUp && (
          <Button onClick={props.onTopUp}>{t('Top up to level up')}</Button>
        )}
      </div>

      <div className='grid gap-2'>
        <div
          className='relative h-4'
          role='progressbar'
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(progress * 100)}
          aria-valuetext={summary}
          aria-label={t('Paid toward the next level')}
        >
          <div className='bg-muted absolute inset-x-0 top-1/2 h-2 -translate-y-1/2 rounded-full' />
          <div
            className='bg-primary absolute top-1/2 left-0 h-2 -translate-y-1/2 rounded-full'
            style={{ width: `${progress * 100}%` }}
          />
          {levels.map((level, index) => {
            const reached = info.paid_total >= level.min_paid
            let nodeClassName = 'border-input bg-card border-2'
            if (reached) {
              nodeClassName = 'bg-primary text-primary-foreground'
            } else if (level.name === next?.name) {
              nodeClassName = 'border-primary bg-card border-2'
            }
            return (
              <span
                key={level.name}
                className={cn(
                  'ring-background absolute top-1/2 grid size-4 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full ring-2',
                  nodeClassName
                )}
                style={{ left: `${((index + 0.5) / levels.length) * 100}%` }}
              >
                {reached && <Check className='size-3' aria-hidden />}
              </span>
            )
          })}
        </div>
        <ol
          className='grid text-center'
          style={{
            gridTemplateColumns: `repeat(${levels.length}, minmax(0, 1fr))`,
          }}
        >
          {levels.map((level) => (
            <li
              key={level.name}
              className={cn(
                'flex flex-col text-xs tabular-nums',
                level.name === current?.name
                  ? 'text-foreground'
                  : 'text-muted-foreground'
              )}
            >
              <span className='font-semibold'>{level.name}</span>
              <span>{userLevelDiscount(level.ratio)}</span>
              <span>
                {sitePaymentCurrency().symbol}
                {formatCompactNumber(level.min_paid)}
              </span>
            </li>
          ))}
        </ol>
      </div>
    </section>
  )
}
