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
import { Coins } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { formatLocalCurrencyAmount } from '@/lib/currency'
import { cn } from '@/lib/utils'

import {
  bonusPercent,
  chainBonusTierFor,
  chainBonusTiers,
  coinsForAmount,
  displayUnitsPerCoin,
  nextChainBonusTier,
} from '../lib/chain-topup'

interface ChainTopupSectionProps {
  /** Preset amounts, in the display currency */
  amountOptions?: number[]
  /** Bonus tiers, display amount to fraction */
  bonusTiers?: Record<string, number>
  /** Opens the deposit address for an amount in the display currency */
  onPay: (amount: number) => void
}

/**
 * The add-funds form when the on-chain deposit is the only way to pay and
 * chain_deposit_amount_options are set. The customer picks an amount in the
 * display currency; the form shows the coins it takes and the bonus it earns,
 * and opens the deposit address with that amount.
 */
export function ChainTopupSection(props: ChainTopupSectionProps) {
  const { t } = useTranslation()
  const rate = displayUnitsPerCoin()
  // The server credits nothing under one coin.
  const minAmount = Math.ceil(rate)
  const presets = useMemo(
    () =>
      (props.amountOptions ?? []).filter(
        (value) => Number.isFinite(value) && value >= minAmount
      ),
    [props.amountOptions, minAmount]
  )
  const tiers = useMemo(
    () => chainBonusTiers(props.bonusTiers),
    [props.bonusTiers]
  )
  const [amount, setAmount] = useState(() => presets[0] ?? minAmount)
  const [input, setInput] = useState(() => String(presets[0] ?? minAmount))

  const coins = coinsForAmount(amount, rate)
  const tier = chainBonusTierFor(tiers, amount)
  const next = nextChainBonusTier(tiers, amount)
  const tooSmall = amount < minAmount

  const choose = (value: number) => {
    setAmount(value)
    setInput(String(value))
  }

  let hint: string | null = null
  if (tier) {
    hint = t('This top-up gets a {{percent}}% bonus: {{bonus}}', {
      percent: bonusPercent(tier.rate),
      bonus: formatLocalCurrencyAmount(amount * tier.rate),
    })
  } else if (next && amount >= minAmount) {
    hint = t('Top up {{amount}} more to get a {{percent}}% bonus', {
      amount: formatLocalCurrencyAmount(next.threshold - amount),
      percent: bonusPercent(next.rate),
    })
  }

  return (
    <div className='space-y-4 sm:space-y-6'>
      {presets.length > 0 && (
        <div className='space-y-2.5 sm:space-y-3'>
          <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
            {t('Amount')}
          </Label>
          <div className='grid grid-cols-2 gap-1.5 sm:gap-3 md:grid-cols-3'>
            {presets.map((value) => {
              const presetTier = chainBonusTierFor(tiers, value)
              return (
                <Button
                  key={value}
                  variant='outline'
                  aria-pressed={amount === value}
                  className={cn(
                    'flex h-auto min-h-16 flex-col items-start rounded-lg px-3 py-2.5 text-left whitespace-normal sm:min-h-[72px] sm:p-4',
                    amount === value
                      ? 'border-foreground bg-foreground/5 dark:border-foreground dark:bg-foreground/10'
                      : 'border-muted'
                  )}
                  onClick={() => choose(value)}
                >
                  <span className='flex w-full items-center justify-between gap-2'>
                    <span className='text-base font-semibold sm:text-lg'>
                      {formatLocalCurrencyAmount(value)}
                    </span>
                    {presetTier && (
                      <span className='text-xs font-medium text-green-600'>
                        {t('+{{percent}}% bonus', {
                          percent: bonusPercent(presetTier.rate),
                        })}
                      </span>
                    )}
                  </span>
                  <span className='text-muted-foreground mt-1.5 w-full text-xs sm:mt-2'>
                    {t('Pay {{amount}}', {
                      amount: `${coinsForAmount(value, rate)} USDT`,
                    })}
                  </span>
                  {presetTier && (
                    <span className='w-full text-xs text-green-600'>
                      {t('Bonus {{amount}}', {
                        amount: formatLocalCurrencyAmount(
                          value * presetTier.rate
                        ),
                      })}
                    </span>
                  )}
                </Button>
              )
            })}
          </div>
        </div>
      )}

      <div className='space-y-2.5 sm:space-y-3'>
        <Label
          htmlFor='chain-topup-amount'
          className='text-muted-foreground text-xs font-medium tracking-wider uppercase'
        >
          {t('Custom Amount')}
        </Label>
        <div className='grid grid-cols-[minmax(0,1fr)_minmax(110px,0.55fr)] gap-2 lg:grid-cols-[minmax(0,1fr)_auto] lg:items-center'>
          <Input
            id='chain-topup-amount'
            type='number'
            inputMode='numeric'
            min={minAmount}
            value={input}
            aria-invalid={tooSmall}
            onChange={(event) => {
              setInput(event.target.value)
              setAmount(Math.max(0, Number.parseInt(event.target.value) || 0))
            }}
            placeholder={t('Minimum {{amount}}', { amount: minAmount })}
            className='h-9 text-base sm:h-10 sm:text-lg'
          />
          <div className='bg-muted/30 flex min-h-9 items-center justify-between gap-2 rounded-md border px-3 lg:min-w-52'>
            <span className='text-muted-foreground truncate text-xs'>
              {t('Amount to pay:')}
            </span>
            <span className='text-sm font-semibold'>
              {tooSmall ? '-' : `${coins} USDT`}
            </span>
          </div>
        </div>
        {tooSmall ? (
          <p className='text-destructive text-xs'>
            {t('Minimum topup amount: {{amount}}', {
              amount: formatLocalCurrencyAmount(minAmount),
            })}
          </p>
        ) : (
          hint && <p className='text-xs text-green-600'>{hint}</p>
        )}
        <p className='text-muted-foreground text-xs'>
          {t('1 USDT or USDC is credited as {{amount}}.', {
            amount: formatLocalCurrencyAmount(rate),
          })}
        </p>
      </div>

      <div className='space-y-2.5 sm:space-y-3'>
        <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
          {t('Payment Method')}
        </Label>
        <div className='grid grid-cols-1 gap-1.5 sm:grid-cols-2 sm:gap-3'>
          <Button
            variant='outline'
            disabled={tooSmall}
            onClick={() => props.onPay(amount)}
            className='min-h-14 min-w-0 justify-start gap-2 rounded-lg px-3 py-2 text-left'
          >
            <Coins className='h-4 w-4 text-green-600' aria-hidden='true' />
            <span className='flex min-w-0 flex-col items-start gap-0.5'>
              <span className='max-w-full truncate'>USDT · USDC</span>
              <span className='text-muted-foreground max-w-full truncate text-[11px] leading-4 font-normal'>
                {t(
                  'BNB Smart Chain, Arbitrum or TRON; credited in about a minute'
                )}
              </span>
            </span>
          </Button>
        </div>
      </div>
    </div>
  )
}
