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
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import { api } from '@/lib/api'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import type { ChainDepositNetwork } from '../../../types'
import { ChainDepositDialog } from '../chain-deposit-dialog'

const EVM = '0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266'
const TRON = 'TWer2Ygk5TEheHp3TPuYeqxmB6SsGZmaL6'

const bsc: ChainDepositNetwork = {
  network: 'bsc',
  name: 'BNB Smart Chain',
  chain_id: 56,
  tokens: [{ symbol: 'USDT', contract: '0x55d3', decimals: 18 }],
}
const tron: ChainDepositNetwork = {
  network: 'tron',
  name: 'TRON (TRC-20)',
  chain_id: 728126428,
  address: TRON,
  tokens: [{ symbol: 'USDT', contract: 'TR7NHq', decimals: 6 }],
}

const i18n = createInstance()

beforeEach(async () => {
  await i18n.use(initReactI18next).init({
    lng: 'en',
    fallbackLng: false,
    nsSeparator: false,
    resources: { en },
    interpolation: { escapeValue: false },
  })
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: { transfers: [] } },
  })
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useSystemConfigStore
    .getState()
    .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
})

function renderDialog(
  networks: ChainDepositNetwork[],
  props: { displayAmount?: number; bonusTiers?: Record<string, number> } = {}
) {
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: { user_id: 1, address: EVM, networks } },
  })
  render(
    <QueryClientProvider client={new QueryClient()}>
      <I18nextProvider i18n={i18n}>
        <ChainDepositDialog open onOpenChange={vi.fn()} amount={0} {...props} />
      </I18nextProvider>
    </QueryClientProvider>
  )
  return post
}

function shownAddress(tail: string): string | null | undefined {
  return screen.getByText(tail.slice(-6), { exact: false }).closest('code')
    ?.textContent
}

it('without TRON from the service the dialog reads as it always has', async () => {
  renderDialog([bsc])
  await screen.findByText('BNB Smart Chain')
  expect(screen.queryByRole('tab')).toBeNull()
  expect(shownAddress(EVM)).toBe(EVM)
  expect(
    screen.getByText(
      'Send only on BNB Smart Chain (BEP-20) or Arbitrum One. Other networks are not supported.'
    )
  ).toBeVisible()
  expect(
    screen.getByText(/Any amount of at least 1 USD is credited at the wallet/)
  ).toBeVisible()
  expect(
    screen.getByText(/Your transfer appears at the top of this window/)
  ).toBeVisible()
  expect(screen.queryByText(/TRON/)).toBeNull()
  expect(screen.queryByText(/USDT or USDC to get/)).toBeNull()
})

it('with no network to list, the address is still shown', async () => {
  renderDialog([{ ...bsc, tokens: [] }])
  expect(await screen.findByText(EVM.slice(-6))).toBeVisible()
  expect(shownAddress(EVM)).toBe(EVM)
})

it('switching to the TRON tab shows the TRON address and its own warning', async () => {
  renderDialog([bsc, tron])
  const evmTab = await screen.findByRole('tab', { name: 'BSC · Arbitrum' })
  expect(evmTab).toHaveAttribute('aria-selected', 'true')
  expect(shownAddress(EVM)).toBe(EVM)
  expect(
    screen.getByText(/For TRON \(TRC-20\), use the TRON address/)
  ).toBeVisible()

  await userEvent.click(screen.getByRole('tab', { name: 'TRON' }))

  expect(screen.getByRole('tab', { name: 'TRON' })).toHaveAttribute(
    'aria-selected',
    'true'
  )
  expect(shownAddress(TRON)).toBe(TRON)
  expect(
    screen.getByText(/Send only USDT on TRON \(TRC-20\) to this address/)
  ).toBeVisible()
  expect(
    screen.getByText(/TRON transfers do not appear in this window/)
  ).toBeVisible()
  expect(screen.queryByText('BNB Smart Chain')).toBeNull()
})

it('opened for a display amount, the dialog names the coins and the bonus and asks no quote', async () => {
  useSystemConfigStore.getState().setConfig({
    currency: {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType: 'CUSTOM',
      customCurrencySymbol: '₽',
      customCurrencyExchangeRate: 82,
    },
  })
  const post = renderDialog([bsc], {
    displayAmount: 10000,
    bonusTiers: { '10000': 0.02 },
  })
  expect(
    await screen.findByText('Send 121.96 USDT or USDC to get ₽ 10,000')
  ).toBeVisible()
  expect(screen.getByText('Plus a 2% bonus: ₽ 200')).toBeVisible()
  expect(screen.getByText(/The bonus is read on each credit/)).toBeVisible()
  expect(post.mock.calls.some(([url]) => String(url).includes('/quote'))).toBe(
    false
  )
})

it('on the TRON tab, a display amount asks for USDT only', async () => {
  useSystemConfigStore.getState().setConfig({
    currency: {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType: 'CUSTOM',
      customCurrencySymbol: '₽',
      customCurrencyExchangeRate: 82,
    },
  })
  renderDialog([bsc, tron], {
    displayAmount: 10000,
    bonusTiers: { '10000': 0.02 },
  })
  expect(
    await screen.findByText('Send 121.96 USDT or USDC to get ₽ 10,000')
  ).toBeVisible()

  await userEvent.click(screen.getByRole('tab', { name: 'TRON' }))

  expect(screen.getByText('Send 121.96 USDT to get ₽ 10,000')).toBeVisible()
  expect(screen.queryByText(/USDT or USDC to get/)).toBeNull()
  expect(screen.getByText(/₽ 82 per USDT\. A smaller amount/)).toBeVisible()
  expect(screen.queryByText(/per USDT or USDC/)).toBeNull()
})
