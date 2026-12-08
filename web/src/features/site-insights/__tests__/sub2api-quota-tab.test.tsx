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
import { PoolTab } from '../components/sub2api-quota-tab'
import {
  getSub2APIQuota,
  type Sub2APIQuotaAccount,
  type Sub2APIQuotaView,
} from '../sub2api-quota'

vi.mock('../sub2api-quota', async (importOriginal) => {
  const original = await importOriginal<typeof import('../sub2api-quota')>()
  return { ...original, getSub2APIQuota: vi.fn() }
})

const quotaMock = vi.mocked(getSub2APIQuota)
const minutesAgo = (minutes: number) =>
  new Date(Date.now() - minutes * 60_000).toISOString()
const minutesFromNow = (minutes: number) =>
  new Date(Date.now() + minutes * 60_000).toISOString()

beforeAll(() => {
  i18next.addResourceBundle('en', 'translation', en.translation, true, true)
})

beforeEach(() => {
  quotaMock.mockReset()
})

function account(
  overrides: Partial<Sub2APIQuotaAccount> = {}
): Sub2APIQuotaAccount {
  return {
    id: 1,
    platform: 'anthropic',
    available: true,
    sampled_at: minutesAgo(1),
    five_hour: { utilization: 26, resets_at: minutesFromNow(120) },
    seven_day: null,
    ...overrides,
  }
}

function view(overrides: Partial<Sub2APIQuotaView> = {}): Sub2APIQuotaView {
  const snapshot = {
    collected_at: minutesAgo(1),
    accounts: [account()],
  }
  return { configured: true, failed: false, snapshot, ...overrides }
}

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

async function tableReady() {
  const table = await screen.findByRole('table')
  return within(table)
}

describe('PoolTab quota table', () => {
  it('shows a measured zero as 0% and a missing window as unknown', async () => {
    quotaMock.mockResolvedValue(
      view({
        snapshot: {
          collected_at: minutesAgo(1),
          accounts: [
            account({
              five_hour: { utilization: 0, resets_at: minutesFromNow(60) },
              seven_day: null,
            }),
          ],
        },
      })
    )
    renderPool()

    const table = await tableReady()
    await waitFor(() => expect(table.getByText('0%')).toBeInTheDocument())
    expect(table.getByText('Unknown')).toBeInTheDocument()
    expect(table.queryByText('100%')).not.toBeInTheDocument()
  })

  it('marks an absent sample timestamp and an unknown reset time as old', async () => {
    quotaMock.mockResolvedValue(
      view({
        snapshot: {
          collected_at: minutesAgo(1),
          accounts: [
            account({
              sampled_at: null,
              seven_day: { utilization: 0, resets_at: null },
            }),
          ],
        },
      })
    )
    renderPool()

    const table = await tableReady()
    await waitFor(() => expect(table.getByText('0%')).toBeInTheDocument())
    expect(table.getAllByText('Unknown')).toHaveLength(1)
    expect(table.getAllByText('Old reading')).toHaveLength(3)
    expect(table.getByText('No reset time recorded')).toBeInTheDocument()
  })

  it('marks a stale snapshot and a reading past its reset time', async () => {
    quotaMock.mockResolvedValue(
      view({
        snapshot: {
          collected_at: minutesAgo(11),
          accounts: [
            account({
              sampled_at: minutesAgo(20),
              five_hour: {
                utilization: 42,
                resets_at: minutesAgo(30),
              },
            }),
          ],
        },
      })
    )
    renderPool()

    expect(await screen.findByText('Stale')).toBeInTheDocument()
    expect(screen.getByText(/^Collected at /)).toBeInTheDocument()
    const table = await tableReady()
    await waitFor(() => expect(table.getByText('42%')).toBeInTheDocument())
    expect(table.getAllByText('Old reading')).toHaveLength(2)
  })

  it('keeps failed readings visible and marks them as read failures', async () => {
    quotaMock.mockResolvedValue(
      view({
        snapshot: {
          collected_at: minutesAgo(1),
          accounts: [
            account({
              read_failed: true,
              five_hour: { utilization: 55, resets_at: minutesFromNow(60) },
              seven_day: { utilization: 100, resets_at: null },
            }),
          ],
        },
      })
    )
    renderPool()

    const table = await tableReady()
    await waitFor(() => expect(table.getByText('55%')).toBeInTheDocument())
    expect(table.getByText('100%')).toBeInTheDocument()
    expect(table.getByText('Read failed')).toBeInTheDocument()
    expect(table.getAllByText('Old reading')).toHaveLength(3)
  })

  it('separates Claude and OpenAI counts and measured coverage', async () => {
    quotaMock.mockResolvedValue(
      view({
        snapshot: {
          collected_at: minutesAgo(1),
          accounts: [
            account({ id: 1 }),
            account({ id: 2, available: false, five_hour: null }),
            account({
              id: 3,
              platform: 'openai',
              seven_day: { utilization: 30, resets_at: null },
            }),
          ],
        },
      })
    )
    renderPool()

    expect(await screen.findByText('1 of 2 active')).toBeInTheDocument()
    expect(screen.getByText('1 of 2 measured')).toBeInTheDocument()
    expect(screen.getByText('1 of 1 active')).toBeInTheDocument()
    expect(screen.getByText('1 of 1 measured')).toBeInTheDocument()
    expect(screen.queryByText('2 of 3 active')).not.toBeInTheDocument()
  })
})

describe('PoolTab states', () => {
  it('shows an unconfigured Sub2API without hiding management', async () => {
    quotaMock.mockResolvedValue(view({ configured: false }))
    renderPool()

    expect(
      await screen.findByText('Sub2API is not configured.')
    ).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: /Open Sub2API accounts/ })
    ).toBeInTheDocument()
  })

  it('shows a failed collection without a snapshot', async () => {
    quotaMock.mockResolvedValue(view({ failed: true, snapshot: null }))
    renderPool()

    expect(
      await screen.findByText('The latest collection failed.')
    ).toBeInTheDocument()
    expect(
      screen.getByText('No account quota has been collected yet.')
    ).toBeInTheDocument()
  })

  it('shows an empty pool with zero coverage', async () => {
    quotaMock.mockResolvedValue(
      view({ snapshot: { collected_at: minutesAgo(1), accounts: [] } })
    )
    renderPool()

    expect(
      await screen.findByText('No accounts are in the pool.')
    ).toBeInTheDocument()
    expect(screen.getAllByText('0 of 0 active')).toHaveLength(2)
    expect(screen.getAllByText('0 of 0 measured')).toHaveLength(2)
  })

  it('shows a request error instead of an empty table', async () => {
    quotaMock.mockRejectedValue(new Error('quota unavailable'))
    renderPool()

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'quota unavailable'
    )
  })
})

describe('PoolTab management and refresh', () => {
  it('keeps the Sub2API management link secondary with its tunnel instruction', async () => {
    quotaMock.mockResolvedValue(view())
    renderPool()

    await screen.findByRole('table')
    const link = screen.getByRole('link', {
      name: /Open Sub2API accounts/,
    })
    expect(link).toHaveAttribute('href', 'http://localhost:8080/admin/accounts')
    expect(link).toHaveAttribute('target', '_blank')
    expect(
      screen.getByText(/Start the SSH tunnel with \.\/tunnel\.sh/)
    ).toBeInTheDocument()
  })

  it('refetches only the quota snapshot from the refresh button', async () => {
    quotaMock
      .mockResolvedValueOnce(
        view({
          snapshot: {
            collected_at: minutesAgo(1),
            accounts: [
              account({
                five_hour: {
                  utilization: 10,
                  resets_at: minutesFromNow(60),
                },
              }),
            ],
          },
        })
      )
      .mockResolvedValueOnce(
        view({
          snapshot: {
            collected_at: minutesAgo(0),
            accounts: [
              account({
                five_hour: {
                  utilization: 20,
                  resets_at: minutesFromNow(60),
                },
              }),
            ],
          },
        })
      )
    renderPool()

    let table = await tableReady()
    await waitFor(() => expect(table.getByText('10%')).toBeInTheDocument())

    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    table = await tableReady()
    await waitFor(() => expect(table.getByText('20%')).toBeInTheDocument())
    expect(quotaMock).toHaveBeenCalledTimes(2)
  })
})
