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
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useDebounce } from '@/hooks/use-debounce'
import { getCurrencyDisplay, getCurrencyLabel } from '@/lib/currency'
import { formatQuota, parseQuotaFromDollars } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { AuthOperationError } from '@/lib/secure-verification'
import { cn } from '@/lib/utils'

import { adjustUserQuota } from '../api'
import { getUserContractBonus } from '../contract-bonus-api'
import { contractBonusRateToPercent } from '../lib/contract-bonus'
import {
  getOfflineTopUpQuote,
  recordOfflineTopUp,
  type OfflineTopUpPayment,
} from '../offline-topup-api'
import type { QuotaAdjustMode } from '../types'
import { useUsers } from './users-provider'

interface UserQuotaDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  userId: number
  currentQuota: number
  onSuccess: () => void
}

// 'offline' records a bank transfer as a paid order (POST
// /api/user/topup/offline): the wallet gets the amount plus the bonus the
// server quotes, and the money counts as revenue.
type DialogMode = QuotaAdjustMode | 'offline'

const MODES: DialogMode[] = ['add', 'subtract', 'override', 'offline']

// The quote endpoint's bound, in whole quota dollars.
const MAX_OFFLINE_AMOUNT = 1_000_000_000

export function UserQuotaDialog(props: UserQuotaDialogProps) {
  const { t } = useTranslation()
  const { requestVerification, verificationActive } = useUsers()
  const [mode, setMode] = useState<DialogMode>('add')
  const [amount, setAmount] = useState('')
  const [money, setMoney] = useState('')
  const [loading, setLoading] = useState(false)

  const { config: currencyConfig, meta: currencyMeta } = getCurrencyDisplay()
  const currencyLabel = getCurrencyLabel()
  const tokensOnly = currencyMeta.kind === 'tokens'
  const offline = mode === 'offline'

  const amountValue = Number.parseFloat(amount) || 0
  const quotaValue = parseQuotaFromDollars(Math.abs(amountValue))

  // An offline order buys whole quota dollars, whatever the display currency.
  const trimmedAmount = amount.trim()
  const offlineAmount =
    /^\d+$/.test(trimmedAmount) &&
    Number(trimmedAmount) > 0 &&
    Number(trimmedAmount) <= MAX_OFFLINE_AMOUNT
      ? Number(trimmedAmount)
      : null
  const quotedAmount = useDebounce(offlineAmount, 300)
  const contractBonus = useQuery({
    queryKey: ['user-contract-bonus', props.userId],
    queryFn: () => getUserContractBonus(props.userId),
    enabled: props.open && offline,
  })
  const quoteQuery = useQuery({
    queryKey: ['offline-topup-quote', props.userId, quotedAmount],
    queryFn: () => getOfflineTopUpQuote(props.userId, quotedAmount ?? 0),
    enabled: props.open && offline && quotedAmount !== null,
  })
  // Only a quote for the amount now typed may set the bonus sent.
  const quote =
    quoteQuery.data && quoteQuery.data.amount === offlineAmount
      ? quoteQuery.data
      : undefined
  const creditedQuota = quote
    ? (quote.amount + quote.bonus) * currencyConfig.quotaPerUnit
    : 0
  const moneyValue = money.trim()
    ? Number.parseFloat(money)
    : (offlineAmount ?? Number.NaN)
  const moneyValid = Number.isFinite(moneyValue) && moneyValue > 0

  const getPreviewText = () => {
    const current = props.currentQuota
    const val = quotaValue
    switch (mode) {
      case 'add':
        return `${t('Current quota')}: ${formatQuota(current)}  +${formatQuota(val)} = ${formatQuota(current + val)}`
      case 'subtract':
        return `${t('Current quota')}: ${formatQuota(current)}  -${formatQuota(val)} = ${formatQuota(current - val)}`
      case 'override': {
        const overrideQuota = parseQuotaFromDollars(amountValue)
        return `${t('Current quota')}: ${formatQuota(current)} → ${formatQuota(overrideQuota)}`
      }
      case 'offline':
        return `${t('Current quota')}: ${formatQuota(current)}  +${formatQuota(creditedQuota)} = ${formatQuota(current + creditedQuota)}`
      default:
        return ''
    }
  }

  const reset = () => {
    setAmount('')
    setMoney('')
    setMode('add')
  }

  const finish = () => {
    reset()
    props.onOpenChange(false)
    props.onSuccess()
  }

  const handleOfflineConfirm = async () => {
    if (!quote || !moneyValid) return
    const payment: OfflineTopUpPayment = {
      user_id: props.userId,
      money: moneyValue,
      amount: quote.amount,
      bonus: quote.bonus,
      // A little in the past: the server refuses a paid_at ahead of its clock.
      paid_at: Math.floor(Date.now() / 1000) - 60,
      backfill: false,
    }
    setLoading(true)
    try {
      const proof = await requestVerification({
        scope: 'admin.user.topup.offline',
        context: payment,
        title: t('Verify to record the offline order'),
        description: t(
          'Confirm your identity before recording {{money}} received, which credits {{credited}}.',
          {
            money: `¥${moneyValue.toLocaleString()}`,
            credited: formatQuota(creditedQuota),
          }
        ),
      })
      if (!proof) return
      await recordOfflineTopUp(payment, proof.proof_token)
      toast.success(t('Offline order recorded'))
      finish()
    } catch (error) {
      handleServerError(
        AuthOperationError.from(error),
        t('Failed to record the offline order')
      )
    } finally {
      setLoading(false)
    }
  }

  const handleConfirm = async () => {
    if (offline) {
      await handleOfflineConfirm()
      return
    }
    if (!amount && mode !== 'override') return
    if (quotaValue <= 0 && mode !== 'override') return

    setLoading(true)
    try {
      const value =
        mode === 'override' ? parseQuotaFromDollars(amountValue) : quotaValue
      const result = await adjustUserQuota({
        id: props.userId,
        action: 'add_quota',
        mode,
        value: mode === 'override' ? value : Math.abs(value),
      })
      if (result.success) {
        toast.success(t('Quota adjusted successfully'))
        finish()
      } else {
        handleServerError(result, t('Failed to adjust quota'))
      }
    } catch (e: unknown) {
      handleServerError(e, t('Failed to adjust quota'))
    } finally {
      setLoading(false)
    }
  }

  const handleCancel = () => {
    reset()
    props.onOpenChange(false)
  }

  const modeLabels: Record<DialogMode, string> = {
    add: t('Add'),
    subtract: t('Subtract'),
    override: t('Override'),
    offline: t('Offline order'),
  }

  let placeholder = t('Enter amount in {{currency}}', {
    currency: currencyLabel,
  })
  if (tokensOnly) placeholder = t('Enter amount in tokens')
  if (offline) placeholder = t('Whole dollars, such as 5000')

  let confirmText = offline ? t('Record order') : t('Confirm')
  if (loading) confirmText = t('Processing...')

  const contractPercent = contractBonus.data
    ? `${contractBonusRateToPercent(contractBonus.data.rate)}%`
    : '—'

  return (
    <Dialog
      // Hidden while the step-up dialog asks for the administrator's identity.
      open={props.open && !verificationActive}
      onOpenChange={props.onOpenChange}
      title={t('Adjust Quota')}
      description={t('Select an operation mode and enter the amount')}
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button variant='outline' onClick={handleCancel}>
            {t('Cancel')}
          </Button>
          <Button
            onClick={handleConfirm}
            disabled={loading || (offline && (!quote || !moneyValid))}
          >
            {confirmText}
          </Button>
        </>
      }
    >
      <div className='space-y-4'>
        <div className='text-muted-foreground text-sm'>{getPreviewText()}</div>

        <div className='space-y-2'>
          <Label>{t('Mode')}</Label>
          <div className='flex flex-wrap gap-1'>
            {MODES.map((m) => (
              <Button
                key={m}
                type='button'
                variant='outline'
                size='sm'
                aria-pressed={mode === m}
                className={cn(
                  mode === m &&
                    'bg-primary text-primary-foreground hover:bg-primary/90 hover:text-primary-foreground'
                )}
                onClick={() => {
                  setMode(m)
                  setAmount('')
                  setMoney('')
                }}
              >
                {modeLabels[m]}
              </Button>
            ))}
          </div>
        </div>

        <div className='space-y-2'>
          <Label htmlFor='quota-dialog-amount'>
            {t('Amount')} ({offline ? 'USD' : currencyLabel})
          </Label>
          <Input
            id='quota-dialog-amount'
            type='number'
            inputMode={offline ? 'numeric' : 'decimal'}
            step={tokensOnly || offline ? 1 : 0.000001}
            min={mode === 'override' ? undefined : 0}
            placeholder={placeholder}
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') handleConfirm()
            }}
          />
        </div>

        {offline && (
          <>
            <div className='space-y-2'>
              <Label htmlFor='quota-dialog-money'>
                {t('Money received (CNY)')}
              </Label>
              <Input
                id='quota-dialog-money'
                type='number'
                inputMode='decimal'
                step={0.01}
                min={0}
                placeholder={
                  offlineAmount === null
                    ? t('Same as the amount when left empty')
                    : String(offlineAmount)
                }
                value={money}
                onChange={(e) => setMoney(e.target.value)}
              />
            </div>

            <dl
              className='bg-muted/40 space-y-1.5 rounded-md border p-3 text-sm'
              aria-live='polite'
            >
              <div className='flex justify-between gap-4'>
                <dt className='text-muted-foreground'>
                  {t('Contract bonus rate')}
                </dt>
                <dd className='tabular-nums'>{contractPercent}</dd>
              </div>
              <div className='flex justify-between gap-4'>
                <dt className='text-muted-foreground'>{t('Amount bought')}</dt>
                <dd className='tabular-nums'>
                  {quote
                    ? formatQuota(quote.amount * currencyConfig.quotaPerUnit)
                    : '—'}
                </dd>
              </div>
              <div className='flex justify-between gap-4'>
                <dt className='text-muted-foreground'>
                  {quote
                    ? t('Bonus ({{percent}}%)', {
                        percent: contractBonusRateToPercent(quote.rate),
                      })
                    : t('Bonus')}
                </dt>
                <dd className='tabular-nums'>
                  {quote
                    ? `+${formatQuota(quote.bonus * currencyConfig.quotaPerUnit)}`
                    : '—'}
                </dd>
              </div>
              <div className='flex justify-between gap-4 border-t pt-1.5 font-medium'>
                <dt>{t('Credited')}</dt>
                <dd className='tabular-nums'>
                  {quote ? formatQuota(creditedQuota) : '—'}
                </dd>
              </div>
            </dl>

            <p className='text-muted-foreground text-xs'>
              {quote && quote.site_rate > quote.contract_rate && (
                <>
                  {t(
                    "The site's {{percent}}% tier for this amount is higher than the contract rate, so it applies.",
                    { percent: contractBonusRateToPercent(quote.site_rate) }
                  )}{' '}
                </>
              )}
              {t('Recorded as a paid offline order and counted as revenue.')}
            </p>
          </>
        )}
      </div>
    </Dialog>
  )
}
