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
 * CoreCode fork: the wallet's first block while Claude accounts are being
 * banned faster than the pool can replace them. It advises anyone topping up
 * for Claude to wait, and says the other models are unaffected. It does not
 * disable payment: a top-up still credits the shared balance. Remove this
 * component, and the strings only it names, when the pool can take new Claude
 * usage again.
 */
import { CircleCheck, TriangleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

const ROWS = [
  {
    icon: TriangleAlert,
    iconClassName: 'text-warning mt-0.5 size-4 shrink-0',
    label: 'Claude models',
    value: 'Hold off on topping up',
    valueClassName: 'text-warning text-sm font-medium',
  },
  {
    icon: CircleCheck,
    iconClassName: 'text-success mt-0.5 size-4 shrink-0',
    label: 'Other models',
    value: 'Working as usual',
    valueClassName: 'text-success text-sm font-medium',
  },
] as const

export function ClaudeSupplyNotice() {
  const { t } = useTranslation()

  return (
    <section
      role='status'
      aria-labelledby='wallet-claude-supply-title'
      className='border-warning/40 bg-warning/10 overflow-hidden rounded-2xl border'
    >
      <div className='flex flex-col gap-3 p-4 sm:p-5'>
        <div className='flex items-start gap-2'>
          <TriangleAlert
            className='text-warning mt-0.5 size-4 shrink-0'
            aria-hidden
          />
          <div className='flex min-w-0 flex-col gap-1'>
            <h2
              id='wallet-claude-supply-title'
              className='text-foreground font-sans text-base font-medium tracking-normal text-balance'
            >
              {t('If you use Claude, please hold off on topping up')}
            </h2>
            <p className='text-muted-foreground text-sm text-pretty'>
              {t(
                'Claude accounts are being banned heavily, and the pool can barely offer any new Claude service. Other models are working as usual.'
              )}
            </p>
          </div>
        </div>
        <div className='grid gap-2 sm:grid-cols-2'>
          {ROWS.map((row) => {
            const Icon = row.icon
            return (
              <div
                key={row.label}
                className='bg-card flex min-w-0 items-start gap-2 rounded-xl border px-3.5 py-3'
              >
                <Icon className={row.iconClassName} aria-hidden />
                <div className='flex min-w-0 flex-col gap-1'>
                  <span className='text-muted-foreground text-xs'>
                    {t(row.label)}
                  </span>
                  <span className={row.valueClassName}>{t(row.value)}</span>
                </div>
              </div>
            )
          })}
        </div>
      </div>
    </section>
  )
}
