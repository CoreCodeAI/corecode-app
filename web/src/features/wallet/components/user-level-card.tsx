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
 * CoreCode: the customer's user level, the discount it gives on every model,
 * and how much more paid in total reaches the next one. Shown on the wallet
 * so the levels are seen where customers top up.
 */
import { Check } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import {
  currentUserLevel,
  formatPaymentMoney,
  nextUserLevel,
  sortedUserLevels,
  userLevelDiscount,
} from '../lib'
import type { UserLevelInfo } from '../types'

export function UserLevelCard(props: { info: UserLevelInfo | undefined }) {
  const { t } = useTranslation()
  const info = props.info
  const levels = sortedUserLevels(info)
  if (!info || levels.length === 0) return null
  const current = currentUserLevel(info)
  const next = nextUserLevel(info)
  const progress = next ? Math.min(info.paid_total / next.min_paid, 1) : 1

  return (
    <section
      aria-labelledby='wallet-user-level-title'
      className='bg-card grid gap-4 rounded-2xl border p-4 shadow-xs sm:p-5 md:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] md:items-center'
    >
      <div className='flex min-w-0 flex-col gap-1.5'>
        <h2
          id='wallet-user-level-title'
          className='text-muted-foreground font-sans text-sm font-medium tracking-normal'
        >
          {t('Member level')}
        </h2>
        <p className='text-[2.25rem] leading-none font-semibold tracking-tight'>
          {current ? current.name : t('No level yet')}
        </p>
        <p className='text-muted-foreground text-xs'>
          {current
            ? t('{{discount}} off every model', {
                discount: userLevelDiscount(current.ratio),
              })
            : t('Levels are unlocked by your total top-ups')}
        </p>
      </div>

      <div className='grid gap-3'>
        <ol className='grid grid-cols-[repeat(auto-fit,minmax(7rem,1fr))] gap-2'>
          {levels.map((level) => (
            <li
              key={level.name}
              className={cn(
                'flex flex-col gap-0.5 rounded-lg border px-3 py-2',
                level.name === current?.name
                  ? 'border-foreground bg-foreground/5'
                  : 'border-muted'
              )}
            >
              <span className='text-muted-foreground flex items-center gap-1 text-xs'>
                {info.paid_total >= level.min_paid && (
                  <Check className='size-3 shrink-0' aria-hidden />
                )}
                {level.name}
              </span>
              <span className='text-base font-semibold tabular-nums'>
                {t('{{discount}} off', {
                  discount: userLevelDiscount(level.ratio),
                })}
              </span>
              <span className='text-muted-foreground text-xs tabular-nums'>
                {formatPaymentMoney(level.min_paid)}
              </span>
            </li>
          ))}
        </ol>
        <div className='grid gap-1.5'>
          <div
            className='bg-muted h-1.5 overflow-hidden rounded-full'
            role='progressbar'
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(progress * 100)}
            aria-label={t('Paid toward the next level')}
          >
            <div
              className='bg-primary h-full rounded-full'
              style={{ width: `${progress * 100}%` }}
            />
          </div>
          <p className='text-muted-foreground text-xs'>
            {next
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
                })}
          </p>
        </div>
      </div>
    </section>
  )
}
