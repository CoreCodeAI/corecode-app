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
import { afterEach, describe, expect, it } from 'vitest'

import { sitePaymentCurrency } from '@/lib/currency'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { formatChargeMoney, formatPaymentMoney } from './format'

function offer(priceBoardCurrencies: string[] | undefined) {
  useSystemConfigStore.getState().setConfig({ priceBoardCurrencies })
}

afterEach(() => offer(undefined))

describe('payment currency', () => {
  it('is yuan while the site lists no currencies', () => {
    for (const listed of [undefined, [], ['CNY', 'USD', 'HKD']]) {
      offer(listed)
      expect(sitePaymentCurrency().code).toBe('CNY')
      expect(formatPaymentMoney(299)).toBe('¥299')
      expect(formatChargeMoney(299, 'zh-CN')).toBe('¥299')
      expect(formatChargeMoney(299, 'en')).toBe('CN¥299')
    }
  })

  it('is rubles on a site whose price board offers them', () => {
    offer(['RUB', 'USD'])
    expect(sitePaymentCurrency().code).toBe('RUB')
    expect(formatPaymentMoney(299)).toBe('₽299')
    expect(formatChargeMoney(299, 'ru')).toBe('₽299')
    expect(formatChargeMoney(299, 'zh-CN')).toBe('₽299')
  })
})
