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
import { resolve } from 'node:path'

import { QueryClient } from '@tanstack/react-query'
import type { AxiosAdapter } from 'axios'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

import { getUptimeStatus } from '@/features/dashboard/api'
import { prefetchOverviewPage } from '@/features/dashboard/lib/prefetch-overview'
import { getFeedbackUnreadCount } from '@/features/feedback/api'
import { prefetchApiKeys } from '@/features/keys/api-keys-query'
import { getPlanGateNotice } from '@/features/plan-gate/api'
import { getUserLogStats } from '@/features/usage-logs/api'
import {
  buildApiParams,
  fetchLogsByCategory,
} from '@/features/usage-logs/lib/utils'
import { prefetchWalletPage } from '@/features/wallet/lib/prefetch'
import { api, getNotice } from '@/lib/api'

// The inline script in index.html that sends the boot requests.
const indexHtml = readFileSync(
  resolve(import.meta.dirname, '../../index.html'),
  'utf8'
)
const bootScript =
  [...indexHtml.matchAll(/<script>([\s\S]*?)<\/script>/g)]
    .map((m) => m[1])
    .find((script) => script.includes('__bootRequests')) ?? ''

const network: string[] = []
const originalAdapter = api.defaults.adapter
let fetched: { url: string; authorization?: string; body?: string }[] = []

const HEADER_URLS = ['/api/notice', '/api/feedback/self/unread']

// The data the server returns for a GET, inside the refresh or on its own.
const dataFor = (url: string) => ({
  success: true,
  data: { items: [], total: 0, count: 0, fromBoot: url },
})

/**
 * Runs the boot script against a server that returns the named prefetch data
 * inside the refresh (`serves`), or one that ignores it, as a release before
 * the prefetch does.
 */
function runBootScript(pathname: string, serves = true) {
  window.history.replaceState(null, '', pathname)
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init: RequestInit = {}) => {
      const headers = (init.headers ?? {}) as Record<string, string>
      const body = typeof init.body === 'string' ? init.body : undefined
      fetched.push({ url, authorization: headers.Authorization, body })
      if (!url.startsWith('/api/user/auth/refresh')) {
        return new Response(JSON.stringify(dataFor(url)), { status: 200 })
      }
      const prefetch: Record<string, unknown> = {}
      if (serves && body) {
        for (const sent of JSON.parse(body).prefetch as string[]) {
          prefetch[sent] = { status: 200, data: dataFor(sent) }
        }
      }
      return new Response(
        JSON.stringify({
          success: true,
          data: { access_token: 'boot-token' },
          prefetch,
        }),
        { status: 200 }
      )
    })
  )
  new Function(bootScript)()
}

const prefetchedUrls = (): string[] => {
  const body = fetched.find(({ url }) =>
    url.startsWith('/api/user/auth/refresh')
  )?.body
  return body ? JSON.parse(body).prefetch : []
}

beforeEach(() => {
  fetched = []
  network.length = 0
  // Path=/ as the server sets it; without it each page path holds its own.
  document.cookie = 'new_api_has_session=1; path=/'
  vi.spyOn(performance, 'now').mockReturnValue(1000)
  api.defaults.adapter = (async (config) => {
    network.push(api.getUri(config))
    return {
      data: { success: true, data: [] },
      status: 200,
      statusText: 'OK',
      headers: {},
      config,
    }
  }) as AxiosAdapter
})

afterEach(() => {
  api.defaults.adapter = originalAdapter
  delete window.__bootRequests
  localStorage.clear()
  document.cookie = 'new_api_has_session=; path=/; max-age=0'
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const dataRequests = () =>
  fetched.filter(
    ({ url }) => !/^\/api\/(status|setup|user\/auth\/refresh)/.test(url)
  )

describe('the page data index.html fetches', () => {
  test('index.html has the boot script', () => {
    expect(bootScript).toContain('boot.data')
  })

  // Every request the overview and its header start on load, as the page
  // makes them.
  async function loadOverview() {
    const queryClient = new QueryClient()
    prefetchOverviewPage(queryClient)
    // The uptime panel's request, sent on mount; the balance card reads the
    // subscriptions through the query the loader prefetched.
    const uptime = getUptimeStatus()
    const notice = getNotice()
    const unread = getFeedbackUnreadCount()
    await Promise.all([uptime, notice, unread])
    await vi.waitFor(() => expect(queryClient.isFetching()).toBe(0))
    return { notice: await notice }
  }

  test('takes the overview and header data from the refresh', async () => {
    runBootScript('/dashboard/overview')
    const { notice } = await loadOverview()

    expect(prefetchedUrls()).toHaveLength(8)
    expect(prefetchedUrls()).toEqual(expect.arrayContaining(HEADER_URLS))
    expect(dataRequests()).toEqual([])
    expect(notice).toEqual(dataFor('/api/notice'))
    expect(network).toEqual([])
  })

  test('fetches the data with the refresh token from a server that does not return it', async () => {
    runBootScript('/dashboard/overview', false)
    await loadOverview()

    expect(dataRequests().map(({ url }) => url)).toEqual(prefetchedUrls())
    for (const request of dataRequests()) {
      expect(request.authorization).toBe('Bearer boot-token')
    }
    expect(network).toEqual([])
  })

  // The sidebar's balance: the daily spend, then the subscriptions.
  const BALANCE_URLS = [
    expect.stringMatching(/^\/api\/data\/self\?/),
    '/api/subscription/self',
  ]

  // A phone: no sidebar until it is opened, and 20 log rows a page.
  function usePhone() {
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: query === '(max-width: 640px)' || query === '(max-width: 767px)',
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
    }))
  }

  test.each([
    ['the default page size', undefined],
    ['the stored page size', '50'],
  ])('serves the keys table with %s', async (_, stored) => {
    if (stored) localStorage.setItem('page-size', stored)
    runBootScript('/keys')
    const queryClient = new QueryClient()
    prefetchApiKeys(queryClient, {})
    await vi.waitFor(() => expect(queryClient.isFetching()).toBe(0))

    expect(prefetchedUrls()).toEqual([
      `/api/token/?p=1&size=${stored ?? 20}`,
      ...BALANCE_URLS,
      ...HEADER_URLS,
    ])
    expect(dataRequests()).toEqual([])
    expect(network).toEqual([])
  })

  test('leaves the sidebar balance out on a phone', () => {
    usePhone()
    runBootScript('/keys')
    expect(prefetchedUrls()).toEqual([
      '/api/token/?p=1&size=20',
      ...HEADER_URLS,
    ])
  })

  test('asks only for the header data on the keys page with search parameters', () => {
    runBootScript('/keys?page=2')
    expect(prefetchedUrls()).toEqual(HEADER_URLS)
  })

  test('serves the wallet', async () => {
    usePhone()
    runBootScript('/wallet')
    // The loader's requests go out only for URLs index.html did not fetch.
    prefetchWalletPage(new QueryClient())
    await getPlanGateNotice()

    expect(prefetchedUrls()).toHaveLength(9)
    expect(prefetchedUrls()).toEqual(expect.arrayContaining(BALANCE_URLS))
    expect(dataRequests()).toEqual([])
    expect(network).toEqual([])
  })

  test('serves one URL to every panel until a request changes data', async () => {
    runBootScript('/keys')
    // The sidebar's balance, then the page's own subscription panel.
    const first = await api.get('/api/subscription/self')
    const second = await api.get('/api/subscription/self')
    expect(second.data).toEqual(first.data)
    expect(network).toEqual([])

    await api.post('/api/token/', {})
    await api.get('/api/subscription/self')
    expect(network).toEqual(['/api/token/', '/api/subscription/self'])
  })

  describe('the usage logs', () => {
    const pageLoad = new Date(2026, 11, 1, 14, 23, 16, 900)

    beforeEach(() => {
      vi.useFakeTimers({ toFake: ['Date'] })
      // Later on each run, so no range an earlier test picked is reused.
      pageLoad.setTime(pageLoad.getTime() + 60_000)
      vi.setSystemTime(pageLoad)
    })

    afterEach(() => {
      vi.useRealTimers()
    })

    // What UsageLogsTable and CommonLogsStats request on their first render,
    // a second and a half after the script ran.
    async function loadLogs(pageSize: number) {
      vi.setSystemTime(pageLoad.getTime() + 1500)
      const params = { searchParams: {}, columnFilters: [], isAdmin: false }
      await fetchLogsByCategory({
        ...params,
        logCategory: 'common',
        page: 1,
        pageSize,
      })
      await getUserLogStats(buildApiParams({ ...params, page: 1, pageSize: 1 }))
    }

    test.each([
      ['a desktop', false, undefined, 100],
      ['a phone', true, undefined, 20],
      ['the stored page size', false, '50', 50],
    ])(
      'serves the table and its totals on %s',
      async (_, phone, stored, rows) => {
        if (phone) usePhone()
        if (stored) localStorage.setItem('page-size', stored)
        runBootScript('/usage-logs/common')
        await loadLogs(rows)

        expect(prefetchedUrls()).toHaveLength(phone ? 4 : 6)
        expect(prefetchedUrls()[0]).toContain(`page_size=${rows}&`)
        expect(dataRequests()).toEqual([])
        expect(network).toEqual([])
      }
    )

    test('asks only for the header data with search parameters', () => {
      runBootScript('/usage-logs/common?page=2')
      expect(prefetchedUrls()).toEqual(HEADER_URLS)
    })
  })

  test('sends the sign-in check without prefetch', () => {
    runBootScript('/sign-in')
    expect(fetched.map(({ url }) => url)).toContain('/api/user/auth/refresh')
    expect(prefetchedUrls()).toEqual([])
  })

  test('fetches nothing without a session hint', () => {
    document.cookie = 'new_api_has_session=; path=/; max-age=0'
    runBootScript('/dashboard/overview')
    expect(fetched.map(({ url }) => url)).not.toContain(
      '/api/user/auth/refresh'
    )
    expect(dataRequests()).toEqual([])
  })
})
