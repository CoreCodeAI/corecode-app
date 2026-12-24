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
import { Link, useLocation } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  selfSubscriptionsQueryOptions,
  useBalanceStatus,
} from '@/features/dashboard/hooks/use-balance-status'
import { useDailySpend } from '@/features/dashboard/hooks/use-customer-overview'
import { parseUserSettings } from '@/features/profile/lib'
import { toIntlLocale } from '@/i18n/languages'
import { getCurrencyDisplay } from '@/lib/currency'
import { formatNumber, formatQuota } from '@/lib/format'
import { ROLE } from '@/lib/roles'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'

import {
  forecastBalance,
  isPromptDue,
  lastShown,
  MIN_DAILY_USD,
  recordPromptShown,
  type BalanceForecast,
  type ShownAt,
} from '../lib/forecast'

/**
 * Whether this account is asked at all. Staff do not pay, a managed wallet has
 * no way to, and a customer who switched reminders off or set their own
 * threshold has said when to hear.
 */
function wantsPrompt(user: AuthUser): boolean {
  if (user.role >= ROLE.ADMIN || user.managed_wallet) return false
  const setting = parseUserSettings(
    typeof user.setting === 'string'
      ? user.setting
      : JSON.stringify(user.setting ?? {})
  )
  return (
    setting.quota_warning_enabled !== false && !setting.quota_warning_threshold
  )
}

function anotherDialogIsOpen(): boolean {
  return (
    document.querySelector('[role="dialog"], [role="alertdialog"]') !== null
  )
}

// Interrupts a heavy customer when the balance lasts under a day, and again
// under three hours, each at most once a day on a browser.
export function BalancePrompt() {
  const user = useAuthStore((s) => s.auth.user)
  if (!user || !wantsPrompt(user)) return null
  return <BalancePromptDialog key={user.id} user={user} />
}

function BalancePromptDialog(props: { user: AuthUser }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const userId = props.user.id
  const onWallet = useLocation({
    select: (location) => location.pathname.startsWith('/wallet'),
  })
  const spend = useDailySpend()
  const status = useBalanceStatus(Number(props.user.quota ?? 0), spend.daily)
  // Until the plans are known, a customer with a live one looks out of credit.
  const plansKnown = useQuery(selfSubscriptionsQueryOptions).isSuccess
  const visit = useRef<ShownAt>({ low: 0, urgent: 0 })
  const [open, setOpen] = useState(false)
  // What the dialog says, fixed when it opens.
  const [notice, setNotice] = useState<
    (BalanceForecast & { available: number }) | null
  >(null)

  // runwayDays is null for an unlimited plan, which cannot run out.
  const forecast =
    plansKnown && status.runwayDays !== null
      ? forecastBalance({
          available: status.available,
          daily: spend.daily,
          minDailyQuota:
            MIN_DAILY_USD * getCurrencyDisplay().config.quotaPerUnit,
        })
      : null

  // The balance refreshes each minute, so a prompt held back by another dialog
  // gets its turn when the balance next moves.
  useEffect(() => {
    if (!forecast || open || onWallet) return
    const now = Date.now()
    const shown = lastShown(userId, visit.current)
    if (!isPromptDue(shown, forecast.level, now) || anotherDialogIsOpen()) {
      return
    }
    visit.current = recordPromptShown(userId, shown, forecast.level, now)
    setNotice({ ...forecast, available: status.available })
    setOpen(true)
  }, [forecast, onWallet, open, status.available, userId])

  if (!notice) return null
  return (
    <Dialog
      open={open}
      onOpenChange={setOpen}
      contentClassName='sm:max-w-md'
      title={t('Your balance will last about {{hours}} h', {
        hours: formatNumber(Math.max(1, Math.floor(notice.hours)), locale),
      })}
      footer={
        <>
          <Button variant='outline' onClick={() => setOpen(false)}>
            {t('Later')}
          </Button>
          <Button render={<Link to='/wallet' />} onClick={() => setOpen(false)}>
            {t('Add credits')}
          </Button>
        </>
      }
    >
      <p className='text-muted-foreground text-sm'>
        {t(
          'You have {{balance}} left and have been using about {{daily}} a day. Requests fail once the balance runs out.',
          {
            balance: formatQuota(notice.available),
            daily: formatQuota(notice.dailyQuota),
          }
        )}
      </p>
    </Dialog>
  )
}
