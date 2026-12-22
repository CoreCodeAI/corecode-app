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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import type {
  NowPaymentsCurrency,
  PaymentMethod,
} from '@/features/wallet/types'
import { statusQueryOptions } from '@/lib/status-query'
import { useSystemConfigStore } from '@/stores/system-config-store'

import * as subscriptionApi from '../api'
import { SubscriptionPurchaseDialog } from '../components/dialogs/subscription-purchase-dialog'
import type { PlanRecord } from '../types'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useSystemConfigStore.getState().setConfig({ priceBoardCurrencies: undefined })
})

const plan: PlanRecord = {
  plan: {
    id: 1,
    title: 'Starter pack',
    price_amount: 9.9,
    currency: 'USD',
    duration_unit: 'day',
    duration_value: 7,
    quota_reset_period: 'never',
    enabled: true,
    sort_order: 0,
    allow_balance_pay: false,
    allow_wallet_overflow: true,
    max_purchase_per_user: 1,
    total_amount: 6000000,
  },
}

const networks: NowPaymentsCurrency[] = [
  { code: 'usdtbsc', coin: 'USDT', network: 'BEP20' },
  { code: 'usdcarb', coin: 'USDC', network: 'Arbitrum' },
]

function renderDialog(
  record: PlanRecord,
  nowPaymentsCurrencies?: NowPaymentsCurrency[],
  checkoutMethods: PaymentMethod[] = [{ type: 'alipay', name: 'Alipay' }],
  chainDepositBonusRate?: number
) {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <SubscriptionPurchaseDialog
        open
        onOpenChange={vi.fn()}
        plan={record}
        checkoutMethods={checkoutMethods}
        nowPaymentsCurrencies={nowPaymentsCurrencies}
        chainDepositBonusRate={chainDepositBonusRate}
      />
    </QueryClientProvider>
  )
}

describe('subscription purchase dialog', () => {
  // Epay charges price_amount as is, in CNY; the stored currency is always
  // USD and says nothing about what the customer pays.
  it('shows the price in the payment currency', () => {
    renderDialog(plan)

    expect(screen.getByText('¥9.9')).toBeVisible()
  })

  // The balance box quotes the price in quota, in the display currency. Next
  // to a CNY price it reads as a second, different price, so a plan that
  // cannot be paid from balance does not show it.
  it('hides balance payment when the plan does not allow it', () => {
    renderDialog(plan)

    expect(screen.queryByText(/\$9\.9/)).toBeNull()
    expect(
      screen.queryByRole('button', { name: 'Pay with Balance' })
    ).toBeNull()
  })

  it('keeps balance payment for a plan that allows it', () => {
    renderDialog({ plan: { ...plan.plan, allow_balance_pay: true } })

    expect(
      screen.getByRole('button', { name: 'Pay with Balance' })
    ).toBeVisible()
  })

  // 299 rubles at 82 a unit is 3.65 units of credit, not 299.
  it('prices a ruble plan and its balance cost at the top-up price', () => {
    useSystemConfigStore
      .getState()
      .setConfig({ priceBoardCurrencies: ['RUB', 'USD'] })
    const client = new QueryClient()
    client.setQueryData<unknown>(statusQueryOptions.queryKey, { price: 82 })
    const rubles = { ...plan.plan, price_amount: 299, allow_balance_pay: true }
    render(
      <QueryClientProvider client={client}>
        <SubscriptionPurchaseDialog
          open
          onOpenChange={vi.fn()}
          plan={{ plan: rubles }}
          userQuota={2_000_000}
        />
      </QueryClientProvider>
    )

    expect(screen.getByText('₽299')).toBeVisible()
    expect(screen.getByText(/\$3\.65/)).toBeVisible()
    expect(
      screen.getByRole('button', { name: 'Pay with Balance' })
    ).toBeEnabled()
  })

  // A user with a deposit address gets no NOWPayments currencies from the
  // server; the balance box tells them how to pay in USDT or USDC instead.
  it('sends a user with a deposit address to top up on-chain first', () => {
    renderDialog(
      { plan: { ...plan.plan, allow_balance_pay: true } },
      [],
      undefined,
      0.01
    )

    expect(
      screen.getByText(
        /top up with an on-chain deposit first \(extra 1% bonus\)/
      )
    ).toBeVisible()
    expect(
      screen.queryByRole('button', { name: 'Pay with USDT / USDC' })
    ).toBeNull()
  })

  it('keeps the on-chain hint away from users without an address', () => {
    renderDialog({ plan: { ...plan.plan, allow_balance_pay: true } }, networks)

    expect(screen.queryByText(/on-chain deposit/)).toBeNull()
  })

  it('offers no USDT / USDC payment when NOWPayments is off', () => {
    renderDialog(plan)

    expect(
      screen.queryByRole('button', { name: 'Pay with USDT / USDC' })
    ).toBeNull()
  })

  // The invoice is the CNY price at the site exchange rate (1 in tests), paid
  // in the network the customer picked.
  it('pays a plan in the chosen USDT / USDC network', async () => {
    const pay = vi
      .spyOn(subscriptionApi, 'paySubscriptionNowPayments')
      .mockResolvedValue({
        success: true,
        message: 'success',
        data: { pay_link: 'https://nowpayments.io/payment/?iid=42' },
      })
    const assign = vi.fn()
    vi.spyOn(window, 'location', 'get').mockReturnValue({
      ...window.location,
      assign,
    })
    renderDialog(plan, networks)

    expect(screen.getByText(/About \$9\.90 in USDT or USDC/)).toBeVisible()
    fireEvent.click(
      screen.getByRole('button', { name: 'Pay with USDT / USDC' })
    )

    await waitFor(() =>
      expect(assign).toHaveBeenCalledWith(
        'https://nowpayments.io/payment/?iid=42'
      )
    )
    expect(pay).toHaveBeenCalledWith({ plan_id: 1, pay_currency: 'usdtbsc' })
  })

  // A Stripe method in the picker opens Stripe Checkout for that method, in
  // this tab; epay is not called.
  it('pays a plan with the Stripe method picked first', async () => {
    const stripePay = vi
      .spyOn(subscriptionApi, 'paySubscriptionStripe')
      .mockResolvedValue({
        success: true,
        message: 'success',
        data: { pay_link: 'https://checkout.stripe.com/c/pay/cs_1' },
      })
    const epayPay = vi.spyOn(subscriptionApi, 'paySubscriptionEpay')
    const assign = vi.fn()
    vi.spyOn(window, 'location', 'get').mockReturnValue({
      ...window.location,
      assign,
    })
    renderDialog(plan, undefined, [
      { type: 'stripe_wechat_pay', name: '微信' },
      { type: 'alipay', name: '支付宝' },
    ])

    fireEvent.click(screen.getByRole('button', { name: 'Pay' }))

    await waitFor(() =>
      expect(assign).toHaveBeenCalledWith(
        'https://checkout.stripe.com/c/pay/cs_1'
      )
    )
    expect(stripePay).toHaveBeenCalledWith({
      plan_id: 1,
      payment_method: 'stripe_wechat_pay',
    })
    expect(epayPay).not.toHaveBeenCalled()
  })

  // A ¥9.9 plan by the WeChat button, whose threshold is ¥50, goes to epay
  // under the Stripe method's name; above the threshold it stays on Stripe.
  it('pays a plan at or below the threshold through epay', async () => {
    const stripePay = vi.spyOn(subscriptionApi, 'paySubscriptionStripe')
    const epayPay = vi
      .spyOn(subscriptionApi, 'paySubscriptionEpay')
      .mockResolvedValue({
        success: true,
        message: 'success',
        data: { type: 'wxpay' },
        url: 'https://pay.example.com/submit.php',
      } as never)
    vi.spyOn(HTMLFormElement.prototype, 'submit').mockImplementation(() => {})
    renderDialog(plan, undefined, [
      { type: 'stripe_wechat_pay', name: '微信', epay_max_money: 50 },
    ])

    fireEvent.click(screen.getByRole('button', { name: 'Pay' }))

    await waitFor(() =>
      expect(epayPay).toHaveBeenCalledWith({
        plan_id: 1,
        payment_method: 'stripe_wechat_pay',
      })
    )
    expect(stripePay).not.toHaveBeenCalled()
  })

  it('keeps a plan above the threshold on Stripe', async () => {
    const stripePay = vi
      .spyOn(subscriptionApi, 'paySubscriptionStripe')
      .mockResolvedValue({
        success: true,
        message: 'success',
        data: { pay_link: 'https://checkout.stripe.com/c/pay/cs_2' },
      })
    const epayPay = vi.spyOn(subscriptionApi, 'paySubscriptionEpay')
    vi.spyOn(window, 'location', 'get').mockReturnValue({
      ...window.location,
      assign: vi.fn(),
    })
    renderDialog(plan, undefined, [
      { type: 'stripe_wechat_pay', name: '微信', epay_max_money: 5 },
    ])

    fireEvent.click(screen.getByRole('button', { name: 'Pay' }))

    await waitFor(() => expect(stripePay).toHaveBeenCalled())
    expect(epayPay).not.toHaveBeenCalled()
  })

  // Safari and iOS block a tab opened after the request answers, so the tab
  // opens in the click and is pointed at the checkout once the URL arrives.
  describe('Stripe checkout tab', () => {
    function fakeTab() {
      return {
        opener: undefined,
        closed: false,
        document: {
          title: '',
          body: { style: { cssText: '' }, textContent: '' },
        },
        location: { href: '' },
        close: vi.fn(),
      }
    }

    function renderStripeDialog() {
      return render(
        <QueryClientProvider client={new QueryClient()}>
          <SubscriptionPurchaseDialog
            open
            onOpenChange={vi.fn()}
            plan={{ plan: { ...plan.plan, stripe_price_id: 'price_1' } }}
            enableStripe
            checkoutMethods={[]}
          />
        </QueryClientProvider>
      )
    }

    it('opens the tab before the request and points it at the checkout', async () => {
      let answer!: (value: unknown) => void
      const pay = vi
        .spyOn(subscriptionApi, 'paySubscriptionStripe')
        .mockReturnValue(new Promise((resolve) => (answer = resolve)) as never)
      const tab = fakeTab()
      const open = vi
        .spyOn(window, 'open')
        .mockReturnValue(tab as unknown as Window)
      renderStripeDialog()

      fireEvent.click(screen.getByRole('button', { name: 'Stripe' }))

      expect(open).toHaveBeenCalledTimes(1)
      expect(open.mock.invocationCallOrder[0]).toBeLessThan(
        pay.mock.invocationCallOrder[0]
      )
      answer({
        success: true,
        message: 'success',
        data: {
          pay_link: 'https://checkout.stripe.com/c/pay/cs_2',
          trade_no: 'T9',
        },
      })
      await waitFor(() =>
        expect(tab.location.href).toBe('https://checkout.stripe.com/c/pay/cs_2')
      )
      expect(tab.close).not.toHaveBeenCalled()
    })

    it('closes the tab when the request fails', async () => {
      vi.spyOn(subscriptionApi, 'paySubscriptionStripe').mockRejectedValue(
        new Error('network down')
      )
      const tab = fakeTab()
      vi.spyOn(window, 'open').mockReturnValue(tab as unknown as Window)
      renderStripeDialog()

      fireEvent.click(screen.getByRole('button', { name: 'Stripe' }))

      await waitFor(() => expect(tab.close).toHaveBeenCalledTimes(1))
      expect(tab.location.href).toBe('')
    })
  })
})
