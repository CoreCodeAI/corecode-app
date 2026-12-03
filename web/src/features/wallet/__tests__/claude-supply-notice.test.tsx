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
import { readFileSync } from 'node:fs'

import { cleanup, render, screen } from '@testing-library/react'
import { createInstance, type i18n as I18n } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { afterEach, expect, it } from 'vitest'

import en from '@/i18n/locales/en.json'
import zhTW from '@/i18n/locales/zh-TW.json'
import zh from '@/i18n/locales/zh.json'

import { ClaudeSupplyNotice } from '../components/claude-supply-notice'

afterEach(() => {
  cleanup()
})

async function renderNotice(lng: 'en' | 'zh' | 'zh-TW') {
  const i18n: I18n = createInstance()
  await i18n.use(initReactI18next).init({
    lng,
    fallbackLng: false,
    nsSeparator: false,
    resources: { en, zh, 'zh-TW': zhTW },
    interpolation: { escapeValue: false },
  })
  return render(
    <I18nextProvider i18n={i18n}>
      <ClaudeSupplyNotice />
    </I18nextProvider>
  )
}

it('tells a Chinese customer not to top up for Claude, and that other models are fine', async () => {
  await renderNotice('zh')

  expect(
    screen.getByRole('status', {
      name: '如果使用 Claude，建议先不要充值',
    })
  ).toBeVisible()
  expect(screen.getByText(/封号严重/)).toBeVisible()
  expect(screen.getByText(/基本无法提供新的 Claude 服务/)).toBeVisible()
  expect(screen.getByText('暂不建议充值')).toBeVisible()
  expect(screen.getByText('目前正常')).toBeVisible()
  expect(screen.queryByRole('button')).toBeNull()
})

it('uses 儲值 in Traditional Chinese', async () => {
  await renderNotice('zh-TW')

  expect(
    screen.getByRole('heading', { name: '如果使用 Claude，建議先不要儲值' })
  ).toBeVisible()
  expect(screen.getByText('暫不建議儲值')).toBeVisible()
  expect(screen.queryByText(/充值/)).toBeNull()
})

it('states the same advice in English', async () => {
  await renderNotice('en')

  expect(
    screen.getByRole('heading', {
      name: 'If you use Claude, please hold off on topping up',
    })
  ).toBeVisible()
  expect(screen.getByText('Hold off on topping up')).toBeVisible()
  expect(screen.getByText('Working as usual')).toBeVisible()
})

it('keeps the notice above the balance on the wallet page', () => {
  const source = readFileSync('src/features/wallet/index.tsx', 'utf8')
  const notice = source.indexOf('<ClaudeSupplyNotice />')
  const balance = source.indexOf('<WalletStatsCard')

  expect(notice).toBeGreaterThan(0)
  expect(notice).toBeLessThan(balance)
})
