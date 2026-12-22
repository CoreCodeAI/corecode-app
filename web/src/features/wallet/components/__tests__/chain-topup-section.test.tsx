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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { ChainTopupSection } from '../chain-topup-section'

const i18n = createInstance()

beforeEach(async () => {
  await i18n.use(initReactI18next).init({
    lng: 'en',
    fallbackLng: false,
    nsSeparator: false,
    resources: { en },
    interpolation: { escapeValue: false },
  })
  useSystemConfigStore.getState().setConfig({
    currency: {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType: 'CUSTOM',
      customCurrencySymbol: '₽',
      customCurrencyExchangeRate: 82,
    },
  })
})

afterEach(() => {
  useSystemConfigStore
    .getState()
    .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
})

function renderSection(onPay = vi.fn()) {
  render(
    <I18nextProvider i18n={i18n}>
      <ChainTopupSection
        amountOptions={[500, 10000, 50000]}
        bonusTiers={{ '10000': 0.02, '50000': 0.03 }}
        onPay={onPay}
      />
    </I18nextProvider>
  )
  return onPay
}

it('a preset shows the coins it takes and, from the first tier, its bonus', () => {
  renderSection()
  const small = screen.getByRole('button', { name: /^₽ 500(?!,)/ })
  expect(small).toHaveTextContent('Pay 6.1 USDT')
  expect(small).not.toHaveTextContent('bonus')
  const tiered = screen.getByRole('button', { name: /₽ 10,000/ })
  expect(tiered).toHaveTextContent('Pay 121.96 USDT')
  expect(tiered).toHaveTextContent('+2% bonus')
  expect(tiered).toHaveTextContent('Bonus ₽ 200')
})

it('choosing a preset and the payment method opens the deposit for that amount', async () => {
  const onPay = renderSection()
  const preset = screen.getByRole('button', { name: /₽ 50,000/ })
  await userEvent.click(preset)
  expect(preset).toHaveAttribute('aria-pressed', 'true')
  expect(screen.getByText('This top-up gets a 3% bonus: ₽ 1,500')).toBeVisible()
  await userEvent.click(screen.getByRole('button', { name: /USDT · USDC/ }))
  expect(onPay).toHaveBeenCalledWith(50000)
})

it('a custom amount under one coin cannot be paid', async () => {
  const onPay = renderSection()
  const input = screen.getByLabelText('Custom Amount')
  await userEvent.clear(input)
  await userEvent.type(input, '50')
  expect(input).toHaveAttribute('aria-invalid', 'true')
  expect(screen.getByText('Minimum topup amount: ₽ 82')).toBeVisible()
  const pay = screen.getByRole('button', { name: /USDT · USDC/ })
  expect(pay).toBeDisabled()
  await userEvent.click(pay)
  expect(onPay).not.toHaveBeenCalled()
})

it('a custom amount under a tier names what it takes to reach it', async () => {
  renderSection()
  const input = screen.getByLabelText('Custom Amount')
  await userEvent.clear(input)
  await userEvent.type(input, '9000')
  expect(
    screen.getByText('Top up ₽ 1,000 more to get a 2% bonus')
  ).toBeVisible()
  expect(screen.getByText('109.76 USDT')).toBeVisible()
})
