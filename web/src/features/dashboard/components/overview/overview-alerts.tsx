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
 * CoreCode fork: warns when the balance is about to run out, because Claude
 * Code requests then fail with 403.
 */
import { Link } from '@tanstack/react-router'
import { ArrowRight, WalletCards } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import type { BalanceHealth } from '../../hooks/use-balance-status'

export function OverviewAlerts(props: {
  balanceHealth: BalanceHealth
  runwayDays: number | null
  /** A first-run account has the checklist instead of a balance alert. */
  firstRun?: boolean
}) {
  const { t } = useTranslation()
  const lowBalance =
    (props.balanceHealth === 'low' || props.balanceHealth === 'empty') &&
    !props.firstRun
  if (!lowBalance) return null

  return (
    <Alert
      className={cn(
        'border-warning/40 bg-warning/8',
        props.balanceHealth === 'empty' &&
          'border-destructive/40 bg-destructive/8'
      )}
    >
      <WalletCards
        className={cn(
          props.balanceHealth === 'empty' ? 'text-destructive' : 'text-warning'
        )}
      />
      <AlertTitle>
        {props.balanceHealth === 'empty'
          ? t('Your balance has run out')
          : t('Your balance runs out in about {{days}} days', {
              days: Math.max(1, Math.floor(props.runwayDays ?? 1)),
            })}
      </AlertTitle>
      <AlertDescription className='flex flex-wrap items-center justify-between gap-3'>
        <span>
          {t(
            'Claude Code requests fail with 403 once the balance is empty. Add credits to keep sessions running.'
          )}
        </span>
        <Button size='sm' render={<Link to='/wallet' />}>
          {t('Add credits')}
          <ArrowRight data-icon='inline-end' />
        </Button>
      </AlertDescription>
    </Alert>
  )
}
