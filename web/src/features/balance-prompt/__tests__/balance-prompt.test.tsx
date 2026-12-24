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
import { QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { createAppQueryClient } from '@/lib/query-client'
import { useAuthStore } from '@/stores/auth-store'

import { BalancePrompt } from '../components/balance-prompt'
import { forecastBalance } from '../lib/forecast'

const USD = 500_000
const HOUR = 60 * 60 * 1000
const NOW = new Date('2026-12-24T15:00:00')

type Visit = {
  balance: number
  user?: Record<string, unknown>
  path?: string
  perDay?: number
  plan?: Record<string, unknown>
  plansFail?: boolean
}

// One visit to the console: $240 a day on each of the last seven days unless
// the visit says otherwise.
async function visit(options: Visit) {
  cleanup()
  const user = {
    id: 7,
    username: 'customer',
    role: 1,
    used_quota: 9000 * USD,
    request_count: 9,
    quota: options.balance * USD,
    ...options.user,
  }
  useAuthStore.getState().auth.setUser(user)
  const rows = Array.from({ length: 7 }, (_, index) => ({
    created_at: Math.floor(Date.now() / 1000) - index * 86400,
    quota: (options.perDay ?? 240) * USD,
    count: 1,
  }))
  vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
    if (url.startsWith('/api/subscription/self')) {
      if (options.plansFail) throw new Error('offline')
      const subscriptions = options.plan ? [{ subscription: options.plan }] : []
      return { data: { success: true, data: { subscriptions } } }
    }
    if (url.startsWith('/api/data/self')) {
      return { data: { success: true, data: rows } }
    }
    return { data: { success: true, data: user } }
  })
  const root = createRootRoute({ component: BalancePrompt })
  const router = createRouter({
    routeTree: root.addChildren(
      ['/keys', '/wallet'].map((path) =>
        createRoute({ getParentRoute: () => root, path })
      )
    ),
    history: createMemoryHistory({ initialEntries: [options.path ?? '/keys'] }),
  })
  await act(async () => {
    render(
      <QueryClientProvider client={createAppQueryClient()}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )
  })
  await act(async () => {
    await vi.advanceTimersByTimeAsync(50)
  })
  return router
}

function setBalance(balance: number) {
  const { user, setUser } = useAuthStore.getState().auth
  if (user) setUser({ ...user, quota: balance * USD })
}

const dialog = () => screen.queryByRole('dialog')

beforeEach(() => {
  vi.useFakeTimers({ now: NOW, shouldAdvanceTime: true })
  window.localStorage.clear()
})

afterEach(() => {
  cleanup()
  useAuthStore.getState().auth.reset()
  vi.restoreAllMocks()
  vi.useRealTimers()
})

it('says how long the balance lasts and leads to the wallet', async () => {
  const router = await visit({ balance: 200 })
  expect(
    screen.getByRole('dialog', { name: 'Your balance will last about 20 h' })
  ).toHaveTextContent(/You have \$200 left .* about \$240 a day/)

  await userEvent
    .setup({ advanceTimers: vi.advanceTimersByTime })
    .click(screen.getByRole('button', { name: 'Add credits' }))
  await waitFor(() => expect(router.state.location.pathname).toBe('/wallet'))
  await waitFor(() => expect(dialog()).toBeNull())
})

it('shows each level once a day, and nothing milder after the urgent one', async () => {
  const seen: [string, boolean][] = []
  const at = async (name: string, hours: number, balance: number) => {
    vi.setSystemTime(NOW.getTime() + hours * HOUR)
    await visit({ balance })
    seen.push([name, dialog() !== null])
  }
  await at('over a day left', 0, 240)
  await at('under a day', 0.1, 235)
  await at('under a day, next page load', 0.2, 230)
  await at('under three hours', 0.3, 25)
  await at('under three hours, next page load', 0.4, 20)
  await at('small top-up', 24.2, 200)
  await at('a day after the urgent one', 24.4, 200)
  expect(seen).toEqual([
    ['over a day left', false],
    ['under a day', true],
    ['under a day, next page load', false],
    ['under three hours', true],
    ['under three hours, next page load', false],
    ['small top-up', false],
    ['a day after the urgent one', true],
  ])
})

it('pops up while the page is open, once', async () => {
  await visit({ balance: 500 })
  expect(dialog()).toBeNull()
  const spend = async (balance: number) => {
    await act(async () => setBalance(balance))
  }
  await spend(100)
  expect(dialog()).not.toBeNull()
  await userEvent
    .setup({ advanceTimers: vi.advanceTimersByTime })
    .click(screen.getByRole('button', { name: 'Later' }))
  await waitFor(() => expect(dialog()).toBeNull())
  await spend(90)
  expect(dialog()).toBeNull()
  vi.setSystemTime(NOW.getTime() + 25 * HOUR)
  await spend(80)
  expect(dialog()).not.toBeNull()
})

it('shows once a visit when storage is blocked', async () => {
  const blocked = () => {
    throw new Error('blocked')
  }
  vi.spyOn(Storage.prototype, 'getItem').mockImplementation(blocked)
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked)
  await visit({ balance: 100 })
  await userEvent
    .setup({ advanceTimers: vi.advanceTimersByTime })
    .click(screen.getByRole('button', { name: 'Later' }))
  await waitFor(() => expect(dialog()).toBeNull())
  await act(async () => setBalance(90))
  expect(dialog()).toBeNull()
})

it.each<[string, Visit]>([
  ['staff', { balance: 100, user: { role: 10 } }],
  ['a managed wallet', { balance: 100, user: { managed_wallet: true } }],
  [
    'reminders switched off',
    { balance: 100, user: { setting: '{"quota_warning_enabled":false}' } },
  ],
  [
    'an own threshold',
    { balance: 100, user: { setting: '{"quota_warning_threshold":5000}' } },
  ],
  ['under $20 a day', { balance: 5, perDay: 19 }],
  ['an empty balance', { balance: 0 }],
  ['the wallet page', { balance: 100, path: '/wallet' }],
  ['plans that did not load', { balance: 100, plansFail: true }],
  [
    'an unlimited plan',
    {
      balance: 100,
      plan: { status: 'active', end_time: 4e9, amount_total: 0 },
    },
  ],
  [
    'a plan with enough left',
    {
      balance: 100,
      plan: { status: 'active', end_time: 4e9, amount_total: 400 * USD },
    },
  ],
])('stays away for %s', async (_name, options) => {
  await visit(options)
  expect(dialog()).toBeNull()
  expect(Object.keys(window.localStorage)).not.toContain(
    'corecode:balance-prompt:7'
  )
})

it('waits for another open dialog', async () => {
  const other = document.createElement('div')
  other.setAttribute('role', 'dialog')
  document.body.append(other)
  await visit({ balance: 100 })
  expect(screen.getAllByRole('dialog')).toEqual([other])
  other.remove()
  await act(async () => setBalance(99))
  expect(dialog()).not.toBeNull()
})

it('counts a burst at once', () => {
  const day = (quota: number) => ({
    day: 0,
    quota,
    requests: 1,
    cacheReadTokens: 0,
    cacheWriteTokens: 0,
  })
  const forecast = (daily: number[]) =>
    forecastBalance({ available: 100, daily: daily.map(day), minDailyQuota: 1 })
  expect(forecast([10, 10, 10, 10, 10, 10, 10])).toBeNull()
  expect(forecast([10, 10, 10, 10, 10, 10, 960])).toMatchObject({
    level: 'urgent',
    hours: 2.5,
  })
  expect(forecast([10, 10, 10, 10, 10, 240, 10])).toMatchObject({
    level: 'low',
    hours: 10,
  })
  expect(forecast([10, 10, 10, 10, 240, 10, 10])).toBeNull()
})
