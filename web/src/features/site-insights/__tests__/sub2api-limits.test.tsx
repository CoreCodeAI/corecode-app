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
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import i18next from 'i18next'
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'

import en from '../../../i18n/locales/en.json'
import { getPoolOutlook } from '../api'
import { outlook } from '../components/__tests__/outlook-fixture'
import { PoolTab } from '../components/sub2api-quota-tab'
import {
  accountsPastLimit,
  getSub2APILimits,
  parseLimitRange,
  saveSub2APILimits,
  type AccountLimits,
  type EffectiveLimit,
  type Sub2APILimits,
  type WindowLimits,
} from '../sub2api-limits'
import { getSub2APIQuota, type Sub2APIQuotaAccount } from '../sub2api-quota'

vi.mock('../api', async (importOriginal) => {
  const original = await importOriginal<typeof import('../api')>()
  return { ...original, getPoolOutlook: vi.fn() }
})

vi.mock('../sub2api-quota', async (importOriginal) => {
  const original = await importOriginal<typeof import('../sub2api-quota')>()
  return { ...original, getSub2APIQuota: vi.fn() }
})

vi.mock('../sub2api-limits', async (importOriginal) => {
  const original = await importOriginal<typeof import('../sub2api-limits')>()
  return {
    ...original,
    getSub2APILimits: vi.fn(),
    saveSub2APILimits: vi.fn(),
  }
})

const limitsMock = vi.mocked(getSub2APILimits)
const saveMock = vi.mocked(saveSub2APILimits)
const NOW = Date.now()
const inMinutes = (minutes: number) =>
  new Date(NOW + minutes * 60_000).toISOString()

function account(id: number, used: number | null): Sub2APIQuotaAccount {
  return {
    id,
    name: `pool-${id}`,
    platform: 'anthropic',
    available: true,
    sampled_at: inMinutes(-1),
    five_hour:
      used === null ? null : { utilization: used, resets_at: inMinutes(120) },
    seven_day: { utilization: 20, resets_at: inMinutes(6000) },
  }
}

const NONE: WindowLimits = { '5h': null, '7d': null }
const fixed = (
  percent: number,
  source: EffectiveLimit['source']
): EffectiveLimit => ({ min: percent, max: percent, percent, source })

/** Account 1 follows the 60–70 default, account 2 has a range of its own. */
function limits(): Sub2APILimits {
  const accounts: AccountLimits[] = [
    {
      id: 1,
      platform: 'anthropic',
      limits: NONE,
      effective: {
        '5h': { min: 60, max: 70, percent: 64, source: 'platform' },
        '7d': fixed(99, 'platform_fixed'),
      },
    },
    {
      id: 2,
      platform: 'anthropic',
      limits: { '5h': { min: 80, max: 90 }, '7d': null },
      effective: {
        '5h': { min: 80, max: 90, percent: null, source: 'account' },
        '7d': fixed(99, 'platform_fixed'),
      },
    },
  ]
  return {
    platforms: [
      {
        platform: 'anthropic',
        limits: { '5h': { min: 60, max: 70 }, '7d': null },
        fallback_percent: 99,
      },
    ],
    accounts,
  }
}

beforeAll(() => {
  i18next.addResourceBundle('en', 'translation', en.translation, true, true)
})

beforeEach(() => {
  vi.mocked(getPoolOutlook).mockReset()
  vi.mocked(getPoolOutlook).mockResolvedValue(outlook({ configured: false }))
  vi.mocked(getSub2APIQuota).mockReset()
  vi.mocked(getSub2APIQuota).mockResolvedValue({
    configured: true,
    failed: false,
    snapshot: {
      collected_at: inMinutes(-1),
      accounts: [account(1, 62), account(2, 85)],
    },
  })
  limitsMock.mockReset()
  limitsMock.mockResolvedValue(limits())
  saveMock.mockReset()
  saveMock.mockResolvedValue(limits())
})

function renderPool() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  return render(
    <QueryClientProvider client={client}>
      <PoolTab />
    </QueryClientProvider>
  )
}

async function accountRow(name: string) {
  const [table] = await screen.findAllByRole('table')
  await within(table).findAllByText(/^Stops at/)
  return within(within(table).getByText(name).closest('tr') as HTMLElement)
}

async function openDefaults() {
  renderPool()
  fireEvent.click(await screen.findByRole('button', { name: 'Default limits' }))
  return within(await screen.findByRole('dialog'))
}

const field = (dialog: ReturnType<typeof within>, window: string) =>
  within(dialog.getByRole('group', { name: window }))

describe('pool account limits', () => {
  it('shows the default, each account’s draw and an account’s own range', async () => {
    renderPool()
    expect(
      await screen.findByText(
        'Accounts stop at these shares used: 5-hour 60%–70%, 7-day 99%.'
      )
    ).toBeInTheDocument()
    const drawn = (await accountRow('pool-1')).getByRole('button', {
      name: 'Stops at 64% (60%–70%)',
    })
    expect(drawn).toBeInTheDocument()
    const own = await accountRow('pool-2')
    expect(
      own.getByRole('button', { name: 'Stops at 80%–90% · Own' })
    ).toBeInTheDocument()
    expect(
      own.getByRole('button', { name: 'Stops at 99%' })
    ).toBeInTheDocument()
  })

  it('saves the defaults of a platform with each window on its own', async () => {
    const dialog = await openDefaults()
    const hours = field(dialog, '5-hour window')
    fireEvent.change(hours.getByLabelText('From (%)'), {
      target: { value: '62' },
    })
    const days = field(dialog, '7-day window')
    expect(
      days.getByText('Follows Sub2API’s single percentage: 99%.')
    ).toBeInTheDocument()
    fireEvent.click(days.getByRole('switch'))
    fireEvent.change(days.getByLabelText('From (%)'), {
      target: { value: '85' },
    })
    fireEvent.change(days.getByLabelText('To (%)'), { target: { value: '90' } })
    fireEvent.click(dialog.getByRole('button', { name: 'Save' }))
    await waitFor(() =>
      expect(saveMock).toHaveBeenCalledWith(
        { platform: 'anthropic' },
        { '5h': { min: 62, max: 70 }, '7d': { min: 85, max: 90 } }
      )
    )
    await waitFor(() =>
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    )
  })

  it('returns an account to the default when its own range is switched off', async () => {
    renderPool()
    const row = await accountRow('pool-2')
    fireEvent.click(row.getByRole('button', { name: 'Stops at 99%' }))
    const dialog = within(
      await screen.findByRole('dialog', { name: 'Limits for pool-2' })
    )
    const hours = field(dialog, '5-hour window')
    fireEvent.click(hours.getByRole('switch'))
    expect(hours.getByText('Follows the default: 60%–70%.')).toBeInTheDocument()
    fireEvent.click(dialog.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saveMock).toHaveBeenCalledTimes(1))
    const [target, saved] = saveMock.mock.calls[0]
    expect('account' in target && target.account.id).toBe(2)
    expect(saved).toEqual({ '5h': null, '7d': null })
  })

  it('warns how many accounts a changed default can stop at once', async () => {
    const dialog = await openDefaults()
    const hours = field(dialog, '5-hour window')
    // Past the bound in force already: nothing changes until the entry does.
    expect(hours.queryByRole('status')).not.toBeInTheDocument()
    fireEvent.change(hours.getByLabelText('From (%)'), {
      target: { value: '50' },
    })
    // Account 2 is past 50% too, but follows its own range.
    expect(hours.getByRole('status')).toHaveTextContent(
      '1 of 1 accounts taking traffic have already used 50% or more.'
    )
  })

  it('refuses a range that ends before it starts', async () => {
    const dialog = await openDefaults()
    fireEvent.change(field(dialog, '5-hour window').getByLabelText('To (%)'), {
      target: { value: '40' },
    })
    expect(
      dialog.getByText(
        'Enter whole numbers from 1 to 100, the first no larger than the second.'
      )
    ).toBeInTheDocument()
    expect(dialog.getByRole('button', { name: 'Save' })).toBeDisabled()
  })

  it('keeps the entries when the save fails and reads what is in force', async () => {
    saveMock.mockRejectedValue(new Error('refused'))
    const dialog = await openDefaults()
    const from = field(dialog, '5-hour window').getByLabelText('From (%)')
    fireEvent.change(from, { target: { value: '65' } })
    const reads = limitsMock.mock.calls.length
    fireEvent.click(dialog.getByRole('button', { name: 'Save' }))
    await waitFor(() =>
      expect(limitsMock.mock.calls.length).toBeGreaterThan(reads)
    )
    expect(from).toHaveValue('65')
  })

  it('says why limits are missing and offers no way to set them', async () => {
    limitsMock.mockRejectedValue(
      new Error('This Sub2API version cannot set limits yet.')
    )
    renderPool()
    expect(
      await screen.findByText(
        'Usage limits could not be read: This Sub2API version cannot set limits yet.'
      )
    ).toBeInTheDocument()
    expect(screen.getAllByText('pool-1').length).toBeGreaterThan(0)
    expect(
      screen.queryByRole('button', { name: /limits|stops at/i })
    ).not.toBeInTheDocument()
  })
})

describe('limit ranges', () => {
  it('reads whole percentages from 1 to 100 in order', () => {
    expect(parseLimitRange('60', ' 70 ')).toEqual({ min: 60, max: 70 })
    expect(parseLimitRange('100', '100')).toEqual({ min: 100, max: 100 })
    for (const [min, max] of [
      ['0', '10'],
      ['70', '60'],
      ['60', '101'],
      ['60.5', '70'],
      ['', '70'],
    ]) {
      expect(parseLimitRange(min, max)).toBeNull()
    }
  })

  it('counts only accounts taking traffic in an open window', () => {
    const past = (item: Sub2APIQuotaAccount) =>
      accountsPastLimit([item], '5h', { min: 60, max: 70 }, NOW).length
    expect(past(account(1, 60))).toBe(1)
    expect(past(account(1, 59))).toBe(0)
    expect(past(account(1, null))).toBe(0)
    expect(past({ ...account(1, 80), available: false })).toBe(0)
    expect(
      past({
        ...account(1, 80),
        five_hour: { utilization: 80, resets_at: inMinutes(-1) },
      })
    ).toBe(0)
  })
})
