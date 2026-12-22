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
import { Gift, ExternalLink, Loader2, Receipt, WalletCards } from 'lucide-react'
import { useState, useEffect, type FormEvent, type ReactNode } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { TitledCard } from '@/components/ui/titled-card'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { toIntlLocale } from '@/i18n/languages'
import { formatCurrencyFromUSD } from '@/lib/currency'
import { cn } from '@/lib/utils'

import {
  bonusRateToPercent,
  findBonusTier,
  findNextBonusTier,
  formatMethodPaymentMoney,
  formatChargeMoney,
  getBonusLabel,
  getDiscountLabel,
  isBonusEligiblePayment,
  isChainDepositPayment,
  getPaymentIcon,
  getMinTopupAmount,
  calculatePresetPricing,
  concurrencyAfterPaying,
  userLevelAfterPaying,
} from '../lib'
import { paymentMethodHint, paymentMethodName } from '../lib/payment-names'
import type {
  PaymentMethod,
  PresetAmount,
  TopupInfo,
  CreemProduct,
  WaffoPayMethod,
} from '../types'
import { CreemProductsSection } from './creem-products-section'

interface RechargeFormCardProps {
  topupInfo: TopupInfo | null
  presetAmounts: PresetAmount[]
  onSelectPreset: (preset: PresetAmount) => void
  topupAmount: number
  onTopupAmountChange: (amount: number) => void
  paymentAmount: number
  /** The payment type paymentAmount was priced for */
  paymentAmountType?: string
  calculating: boolean
  /** The amount to pay could not be calculated for the current amount */
  calculationFailed?: boolean
  onPaymentMethodSelect: (method: PaymentMethod) => void
  paymentLoading: string | null
  redemptionCode: string
  onRedemptionCodeChange: (code: string) => void
  onRedeem: () => void
  redeeming: boolean
  topupLink?: string
  loading?: boolean
  priceRatio?: number
  usdExchangeRate?: number
  onOpenBilling?: () => void
  creemProducts?: CreemProduct[]
  enableCreemTopup?: boolean
  onCreemProductSelect?: (product: CreemProduct) => void
  enableWaffoTopup?: boolean
  waffoPayMethods?: WaffoPayMethod[]
  waffoMinTopup?: number
  onWaffoMethodSelect?: (method: WaffoPayMethod, index: number) => void
  enableWaffoPancakeTopup?: boolean
  /**
   * The on-chain deposit's own form, shown in place of the "added by the
   * operator" notice when the wallet offers no other way to pay.
   */
  chainTopup?: ReactNode
}

export function RechargeFormCard({
  topupInfo,
  presetAmounts,
  onSelectPreset,
  topupAmount,
  onTopupAmountChange,
  paymentAmount,
  paymentAmountType,
  calculating,
  calculationFailed,
  onPaymentMethodSelect,
  paymentLoading,
  redemptionCode,
  onRedemptionCodeChange,
  onRedeem,
  redeeming,
  topupLink,
  loading,
  priceRatio = 1,
  usdExchangeRate = 1,
  onOpenBilling,
  creemProducts,
  enableCreemTopup,
  onCreemProductSelect,
  enableWaffoTopup,
  waffoPayMethods,
  waffoMinTopup,
  onWaffoMethodSelect,
  enableWaffoPancakeTopup,
  chainTopup,
}: RechargeFormCardProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [localAmount, setLocalAmount] = useState(topupAmount.toString())

  useEffect(() => {
    // Empty string must survive, otherwise the field can never be cleared
    setLocalAmount((prev) =>
      prev === '' && topupAmount === 0 ? prev : topupAmount.toString()
    )
  }, [topupAmount])

  // Whole amounts only: the server charges an integer, so a fraction is
  // dropped as it is typed instead of being rounded at payment time.
  const handleAmountChange = (value: string) => {
    const digits = value
      .split('.')[0]
      .replaceAll(/\D/g, '')
      .replace(/^0+(?=\d)/, '')
    setLocalAmount(digits)
    onTopupAmountChange(Number.parseInt(digits, 10) || 0)
  }

  const handleRedeemSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!redeeming) onRedeem()
  }

  const hasConfigurableTopup =
    topupInfo?.enable_online_topup ||
    topupInfo?.enable_stripe_topup ||
    enableWaffoTopup ||
    enableWaffoPancakeTopup
  const hasAnyTopup = hasConfigurableTopup || enableCreemTopup
  const hasStandardPaymentMethods =
    Array.isArray(topupInfo?.pay_methods) && topupInfo.pay_methods.length > 0
  const hasWaffoPaymentMethods =
    Array.isArray(waffoPayMethods) && waffoPayMethods.length > 0
  const minTopup = getMinTopupAmount(topupInfo)
  // Bonus tiers only reward online epay orders, so they are shown only when the
  // customer can pay that way.
  const bonusTiers = topupInfo?.bonus
  const bonusAvailable =
    !!bonusTiers &&
    Object.keys(bonusTiers).length > 0 &&
    !!topupInfo?.pay_methods?.some((method) =>
      isBonusEligiblePayment(method.type)
    )
  const customBonusTier = bonusAvailable
    ? findBonusTier(bonusTiers, topupAmount)
    : null
  const nextBonusTier = bonusAvailable
    ? findNextBonusTier(bonusTiers, topupAmount)
    : null
  // A limited-time sale: the operator's headline and the highest rate, so the
  // banner's figure always matches the tiers the server applies.
  const bonusCampaign = bonusAvailable
    ? (topupInfo?.bonus_campaign?.trim() ?? '')
    : ''
  const topBonusTier = bonusCampaign
    ? findBonusTier(bonusTiers, Number.POSITIVE_INFINITY)
    : null
  const amountBelowMin = topupAmount < minTopup
  let amountError: string | null = null
  if (amountBelowMin) {
    amountError = t('Minimum topup amount: {{amount}}', { amount: minTopup })
  } else if (calculationFailed && !calculating) {
    amountError = t(
      'Could not calculate the amount to pay. Pick a payment method to try again.'
    )
  }
  const redemptionEnabled = topupInfo?.enable_redemption !== false

  // CoreCode fork: say what this card can do today instead of describing a
  // payment form that is not there.
  let addFundsDescription = t('Choose an amount and payment method')
  if (!hasAnyTopup && !chainTopup) {
    addFundsDescription = redemptionEnabled
      ? t('Online payment is not open yet. Redeem a code to add credits.')
      : t('Adding credits online is not open yet.')
  }

  if (loading) {
    return (
      <Card data-card-hover='false' className='gap-0 overflow-hidden py-0'>
        <CardHeader className='border-b p-3 !pb-3 sm:p-5 sm:!pb-5'>
          <Skeleton className='h-6 w-32' />
          <Skeleton className='mt-2 h-4 w-48' />
        </CardHeader>
        <CardContent className='space-y-4 p-3 sm:space-y-6 sm:p-5'>
          <div className='space-y-4 sm:space-y-6'>
            {/* Preset Amounts Skeleton */}
            <div className='space-y-3'>
              <Skeleton className='h-3 w-16' />
              <div className='grid grid-cols-3 gap-1.5 sm:gap-3'>
                {Array.from({ length: 6 }, (_, index) => `preset-${index}`).map(
                  (key) => (
                    <Skeleton key={key} className='h-[72px] rounded-lg' />
                  )
                )}
              </div>
            </div>

            {/* Custom Amount Input Skeleton */}
            <div className='space-y-3'>
              <Skeleton className='h-3 w-28' />
              <Skeleton className='h-[42px] w-full' />
            </div>

            {/* Payment Methods Skeleton */}
            <div className='space-y-3'>
              <Skeleton className='h-3 w-32' />
              <div className='flex flex-wrap gap-3'>
                {['primary', 'secondary', 'tertiary'].map((key) => (
                  <Skeleton key={key} className='h-10 w-24 rounded-lg' />
                ))}
              </div>
            </div>
          </div>

          {/* Redemption Code Section Skeleton */}
          <div className='space-y-3 border-t pt-8'>
            <Skeleton className='h-3 w-24' />
            <div className='flex gap-2'>
              <Skeleton className='h-10 flex-1' />
              <Skeleton className='h-10 w-20' />
            </div>
          </div>
        </CardContent>
      </Card>
    )
  }

  return (
    <TitledCard
      title={t('Add Funds')}
      description={addFundsDescription}
      icon={<WalletCards className='h-4 w-4' />}
      iconTone='success'
      disableHoverEffect
      action={
        onOpenBilling ? (
          <Button
            variant='outline'
            size='sm'
            onClick={onOpenBilling}
            className='w-full gap-2 sm:w-auto'
          >
            <Receipt className='h-4 w-4' />
            {t('Order History')}
          </Button>
        ) : null
      }
      contentClassName='space-y-4 sm:space-y-6'
    >
      {/* Online Topup Section */}
      {hasAnyTopup ? (
        <div className='space-y-4 sm:space-y-6'>
          {hasConfigurableTopup && (
            <>
              {bonusCampaign && (
                <Alert
                  variant='destructive'
                  className='border-destructive/30 bg-destructive/5'
                >
                  <Gift />
                  <AlertTitle className='font-semibold'>
                    {bonusCampaign}
                  </AlertTitle>
                  {topBonusTier && (
                    <AlertDescription>
                      {t(
                        'Up to {{percent}}% bonus, credited with the payment.',
                        { percent: bonusRateToPercent(topBonusTier.rate) }
                      )}
                    </AlertDescription>
                  )}
                </Alert>
              )}
              {presetAmounts.length > 0 && (
                <div className='space-y-2.5 sm:space-y-3'>
                  <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
                    {t('Amount')}
                  </Label>
                  {/* Six presets fill two rows of three. */}
                  <div className='grid grid-cols-3 gap-1.5 sm:gap-3'>
                    {presetAmounts.map((preset) => {
                      const discount =
                        preset.discount ||
                        topupInfo?.discount?.[preset.value] ||
                        1.0
                      const { actualPrice, savedAmount, hasDiscount } =
                        calculatePresetPricing(
                          preset.value,
                          priceRatio,
                          discount,
                          usdExchangeRate
                        )
                      const bonusTier = bonusAvailable
                        ? findBonusTier(bonusTiers, preset.value)
                        : null
                      const raisedConcurrency = concurrencyAfterPaying(
                        topupInfo?.concurrency,
                        actualPrice
                      )
                      const raisedLevel = userLevelAfterPaying(
                        topupInfo?.user_level,
                        actualPrice
                      )
                      return (
                        <Button
                          key={preset.value}
                          variant='outline'
                          className={cn(
                            'flex h-auto min-h-16 flex-col items-start rounded-lg px-3 py-2.5 text-left whitespace-normal sm:min-h-[72px] sm:p-4',
                            topupAmount === preset.value
                              ? 'border-foreground bg-foreground/5 dark:border-foreground dark:bg-foreground/10'
                              : 'border-muted'
                          )}
                          aria-pressed={topupAmount === preset.value}
                          onClick={() => onSelectPreset(preset)}
                        >
                          <div className='flex w-full flex-wrap items-center justify-between gap-x-2 gap-y-1'>
                            <div className='text-base font-semibold sm:text-lg'>
                              {formatCurrencyFromUSD(preset.value)}
                            </div>
                            {(hasDiscount || bonusTier) && (
                              <div className='text-success flex flex-col items-end text-xs font-medium'>
                                {hasDiscount && (
                                  <span>{getDiscountLabel(discount, t)}</span>
                                )}
                                {bonusTier && (
                                  <span
                                    className={cn(
                                      bonusCampaign &&
                                        'bg-destructive/10 text-destructive rounded px-1.5 py-0.5 whitespace-nowrap'
                                    )}
                                  >
                                    {getBonusLabel(bonusTier.rate, t)}
                                  </span>
                                )}
                              </div>
                            )}
                          </div>
                          <div
                            className={cn(
                              'text-muted-foreground mt-1.5 w-full text-xs sm:mt-2',
                              // A phone shows six amounts at once, so the price
                              // line is dropped there when it only repeats the
                              // amount.
                              !hasDiscount && 'hidden sm:block'
                            )}
                          >
                            {hasDiscount && savedAmount > 0 ? (
                              <Trans
                                t={t}
                                i18nKey='Pay {{amount}} <savings>• Save {{saved}}</savings>'
                                values={{
                                  amount: formatChargeMoney(
                                    actualPrice,
                                    locale
                                  ),
                                  saved: formatChargeMoney(savedAmount, locale),
                                }}
                                components={{
                                  savings: <span className='text-success' />,
                                }}
                              />
                            ) : (
                              t('Pay {{amount}}', {
                                amount: formatChargeMoney(actualPrice, locale),
                              })
                            )}
                          </div>
                          {bonusTier && (
                            <div className='text-success mt-0.5 hidden w-full text-xs sm:block'>
                              {t('Bonus {{amount}}', {
                                amount: formatCurrencyFromUSD(
                                  preset.value * bonusTier.rate
                                ),
                              })}
                            </div>
                          )}
                          {raisedConcurrency && (
                            <div className='text-primary mt-0.5 w-full text-xs font-medium'>
                              {t('Concurrency up to {{count}}', {
                                count: raisedConcurrency,
                              })}
                            </div>
                          )}
                          {raisedLevel && (
                            <div className='text-primary mt-0.5 w-full text-xs font-medium'>
                              {t('Reaches {{level}}', {
                                level: raisedLevel.name,
                              })}
                            </div>
                          )}
                        </Button>
                      )
                    })}
                  </div>
                </div>
              )}

              <div className='space-y-2.5 sm:space-y-3'>
                <Label
                  htmlFor='topup-amount'
                  className='text-muted-foreground text-xs font-medium tracking-wider uppercase'
                >
                  {t('Custom Amount')}
                </Label>
                <div className='grid grid-cols-[minmax(0,1fr)_minmax(110px,0.55fr)] gap-2 lg:grid-cols-[minmax(0,1fr)_auto] lg:items-center'>
                  <Input
                    id='topup-amount'
                    type='text'
                    inputMode='numeric'
                    pattern='[0-9]*'
                    autoComplete='off'
                    value={localAmount}
                    onChange={(e) => handleAmountChange(e.target.value)}
                    aria-invalid={amountError ? true : undefined}
                    aria-describedby={
                      amountError ? 'topup-amount-error' : undefined
                    }
                    placeholder={t('Minimum {{amount}}', { amount: minTopup })}
                    className='h-9 text-base sm:h-10 sm:text-lg'
                  />
                  <div className='bg-muted/30 flex min-h-9 items-center justify-between gap-2 rounded-md border px-3 lg:min-w-52'>
                    <span className='text-muted-foreground truncate text-xs'>
                      {t('Amount to pay:')}
                    </span>
                    {calculating ? (
                      <Skeleton className='h-5 w-16' />
                    ) : (
                      <span className='text-sm font-semibold'>
                        {formatMethodPaymentMoney(
                          paymentAmount,
                          paymentAmountType,
                          locale
                        )}
                      </span>
                    )}
                  </div>
                </div>
                {amountError && (
                  <p
                    id='topup-amount-error'
                    role='alert'
                    className='text-destructive text-xs font-medium'
                  >
                    {amountError}
                  </p>
                )}
                {customBonusTier && (
                  <p className='text-success text-xs font-medium'>
                    {t('Bonus {{amount}}', {
                      amount: formatCurrencyFromUSD(
                        topupAmount * customBonusTier.rate
                      ),
                    })}{' '}
                    ({getBonusLabel(customBonusTier.rate, t)})
                  </p>
                )}
                {nextBonusTier && (
                  <p className='text-muted-foreground text-xs'>
                    {t('Top up {{amount}} more to get {{rate}}% bonus', {
                      amount: formatCurrencyFromUSD(
                        nextBonusTier.threshold - topupAmount
                      ),
                      rate: bonusRateToPercent(nextBonusTier.rate),
                    })}
                  </p>
                )}
                {bonusAvailable && (
                  <p className='text-muted-foreground text-xs'>
                    {t('Bonus applies to online payments only.')}
                  </p>
                )}
              </div>

              <div className='space-y-2.5 sm:space-y-3'>
                <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
                  {t('Payment Method')}
                </Label>
                {hasStandardPaymentMethods ? (
                  <div className='grid grid-cols-2 gap-1.5 sm:gap-3 lg:grid-cols-3'>
                    {topupInfo?.pay_methods?.map((method) => {
                      const methodName = paymentMethodName(method, t)
                      const minTopup = Math.max(
                        method.min_topup || 0,
                        getMinTopupAmount(topupInfo)
                      )
                      // An on-chain deposit takes no amount.
                      const disabled =
                        !isChainDepositPayment(method.type) &&
                        minTopup > topupAmount
                      const disabledReason = disabled
                        ? t('Minimum topup amount: {{amount}}', {
                            amount: minTopup,
                          })
                        : undefined
                      const disabledLabel = disabled
                        ? `${t('Minimum:')} ${minTopup}`
                        : undefined
                      const hint = paymentMethodHint(
                        method,
                        t,
                        // With no bonus on offer, nothing needs a warning.
                        !bonusAvailable || isBonusEligiblePayment(method.type)
                      )

                      const button = (
                        <Button
                          key={method.type}
                          variant='outline'
                          onClick={() => onPaymentMethodSelect(method)}
                          disabled={disabled || !!paymentLoading}
                          title={disabledReason}
                          aria-label={
                            disabledReason
                              ? `${methodName}. ${disabledReason}`
                              : methodName
                          }
                          className='h-auto min-h-14 min-w-0 justify-start gap-2 rounded-lg px-3 py-2 text-left whitespace-normal'
                        >
                          {paymentLoading === method.type ? (
                            <Loader2 className='h-4 w-4 animate-spin' />
                          ) : (
                            getPaymentIcon(
                              method.type,
                              'h-4 w-4',
                              method.icon,
                              methodName
                            )
                          )}
                          <span className='flex min-w-0 flex-col items-start gap-0.5'>
                            <span className='max-w-full truncate'>
                              {methodName}
                            </span>
                            {disabledLabel && (
                              <span className='text-muted-foreground max-w-full truncate text-[11px] leading-4 font-normal'>
                                {disabledLabel}
                              </span>
                            )}
                            {hint && (
                              <span
                                className={cn(
                                  'max-w-full text-[11px] leading-4',
                                  isChainDepositPayment(method.type)
                                    ? 'text-success font-medium'
                                    : 'text-muted-foreground font-normal'
                                )}
                              >
                                {hint}
                              </span>
                            )}
                          </span>
                        </Button>
                      )

                      return disabled ? (
                        <TooltipProvider key={method.type}>
                          <Tooltip>
                            <TooltipTrigger render={button} />
                            <TooltipContent>{disabledReason}</TooltipContent>
                          </Tooltip>
                        </TooltipProvider>
                      ) : (
                        button
                      )
                    })}
                  </div>
                ) : null}
                {!hasStandardPaymentMethods && !hasWaffoPaymentMethods && (
                  <Alert>
                    <AlertDescription>
                      {t(
                        'No payment methods available. Please contact administrator.'
                      )}
                    </AlertDescription>
                  </Alert>
                )}
              </div>

              {enableWaffoTopup &&
                hasWaffoPaymentMethods &&
                onWaffoMethodSelect && (
                  <div className='space-y-2.5 sm:space-y-3'>
                    <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
                      {t('Waffo Payment')}
                    </Label>
                    <div className='grid grid-cols-2 gap-1.5 sm:gap-3 lg:grid-cols-3'>
                      {waffoPayMethods?.map((method, index) => {
                        const loadingKey = `waffo-${index}`
                        const methodKey = `${method.payMethodType ?? 'unknown'}-${method.payMethodName ?? method.name}`
                        const waffoMin = Math.max(waffoMinTopup || 0, minTopup)
                        const belowMin = waffoMin > topupAmount
                        const disabledReason = belowMin
                          ? t('Minimum topup amount: {{amount}}', {
                              amount: waffoMin,
                            })
                          : undefined
                        const disabledLabel = belowMin
                          ? `${t('Minimum:')} ${waffoMin}`
                          : undefined

                        let methodIcon = getPaymentIcon('waffo')
                        if (paymentLoading === loadingKey) {
                          methodIcon = (
                            <Loader2 className='h-4 w-4 animate-spin' />
                          )
                        } else if (method.icon) {
                          methodIcon = (
                            <img
                              src={method.icon}
                              alt={method.name}
                              className='h-4 w-4 object-contain'
                            />
                          )
                        }

                        const button = (
                          <Button
                            key={methodKey}
                            variant='outline'
                            onClick={() => onWaffoMethodSelect(method, index)}
                            disabled={belowMin || !!paymentLoading}
                            title={disabledReason}
                            aria-label={
                              disabledReason
                                ? `${method.name}. ${disabledReason}`
                                : method.name
                            }
                            className='h-auto min-h-14 min-w-0 justify-start gap-2 rounded-lg px-3 py-2 text-left whitespace-normal'
                          >
                            {methodIcon}
                            <span className='flex min-w-0 flex-col items-start gap-0.5'>
                              <span className='max-w-full truncate'>
                                {method.name}
                              </span>
                              {disabledLabel && (
                                <span className='text-muted-foreground max-w-full truncate text-[11px] leading-4 font-normal'>
                                  {disabledLabel}
                                </span>
                              )}
                              {bonusAvailable && (
                                <span className='text-muted-foreground max-w-full text-[11px] leading-4 font-normal'>
                                  {t('No bonus on this method')}
                                </span>
                              )}
                            </span>
                          </Button>
                        )

                        return belowMin ? (
                          <TooltipProvider key={methodKey}>
                            <Tooltip>
                              <TooltipTrigger render={button} />
                              <TooltipContent>{disabledReason}</TooltipContent>
                            </Tooltip>
                          </TooltipProvider>
                        ) : (
                          button
                        )
                      })}
                    </div>
                  </div>
                )}
            </>
          )}
        </div>
      ) : (
        (chainTopup ?? null)
      )}

      {/* Creem Products Section */}
      {enableCreemTopup &&
        Array.isArray(creemProducts) &&
        creemProducts.length > 0 &&
        onCreemProductSelect && (
          <div className='space-y-2.5 border-t pt-4 sm:space-y-3 sm:pt-6'>
            <Label className='text-muted-foreground text-xs font-medium tracking-wider uppercase'>
              {t('Creem Payment')}
            </Label>
            <CreemProductsSection
              products={creemProducts}
              onProductSelect={onCreemProductSelect}
            />
          </div>
        )}

      {/* Redemption Code Section */}
      {redemptionEnabled ? (
        <div
          className={cn(
            'space-y-2.5 sm:space-y-3',
            (hasAnyTopup || chainTopup) && 'border-t pt-4 sm:pt-6'
          )}
        >
          <div className='flex items-center gap-2'>
            <IconBadge tone='warning' size='xs'>
              <Gift />
            </IconBadge>
            <Label
              htmlFor='redemption-code'
              className='text-muted-foreground text-xs font-medium tracking-wider uppercase'
            >
              {t('Have a Code?')}
            </Label>
          </div>
          <form
            onSubmit={handleRedeemSubmit}
            className='grid grid-cols-[minmax(0,1fr)_auto] gap-2'
          >
            <Input
              id='redemption-code'
              value={redemptionCode}
              onChange={(e) => onRedemptionCodeChange(e.target.value)}
              placeholder={t('Enter your redemption code')}
              className='h-9 min-w-0'
            />
            <Button
              type='submit'
              disabled={redeeming}
              variant='outline'
              className='h-9 px-4'
            >
              {redeeming && <Loader2 className='mr-2 h-4 w-4 animate-spin' />}
              {t('Redeem')}
            </Button>
          </form>
          {topupLink && (
            <p className='text-muted-foreground text-xs'>
              {t('Need a redemption code?')}{' '}
              <a
                href={topupLink}
                target='_blank'
                rel='noopener noreferrer'
                className='inline-flex items-center gap-1 underline-offset-4 hover:underline'
              >
                {t('Get one here')}
                <ExternalLink className='h-3 w-3' />
              </a>
            </p>
          )}
        </div>
      ) : (
        !hasAnyTopup &&
        !chainTopup && (
          <div className='flex flex-col items-start gap-3 rounded-xl border border-dashed px-4 py-5'>
            <IconBadge tone='warning' size='md'>
              <Gift />
            </IconBadge>
            <div className='space-y-1'>
              <p className='text-sm font-medium'>
                {t('Credits are added by the operator for now')}
              </p>
              <p className='text-muted-foreground text-sm text-pretty'>
                {t(
                  'Online payment and redemption codes are not open yet. Contact us with your account email and the amount you need.'
                )}
              </p>
            </div>
            {topupLink && (
              <Button
                size='sm'
                render={
                  <a
                    href={topupLink}
                    target='_blank'
                    rel='noopener noreferrer'
                  />
                }
              >
                {t('Contact us')}
                <ExternalLink data-icon='inline-end' />
              </Button>
            )}
          </div>
        )
      )}
    </TitledCard>
  )
}
