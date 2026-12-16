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
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, test, vi } from 'vitest'

import { PageFooterProvider } from '@/components/layout/components/page-footer'
import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import { usageLogSchema } from '../../data/schema'
import { UsageLogsProvider } from '../usage-logs-provider'
import { UsageLogsTable } from '../usage-logs-table'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.setState(useAuthStore.getInitialState(), true)
  useSystemConfigStore.setState(useSystemConfigStore.getInitialState(), true)
  localStorage.clear()
})

test('the first next-page click reuses the admin cursor when the URL gains the default page size', async ({
  onTestFinished,
}) => {
  useAuthStore
    .getState()
    .auth.setUser({ id: 1, username: 'tester', role: ROLE.ADMIN })
  const pages: URLSearchParams[] = []
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (!url.startsWith('/api/log?')) {
      return { data: { success: true, data: [] } }
    }
    const query = new URL(url, 'https://example.test').searchParams
    pages.push(query)
    const page = Number(query.get('p'))
    const size = Number(query.get('page_size'))
    return {
      data: {
        success: true,
        data: {
          items: [
            usageLogSchema.parse({
              id: 31 - page,
              user_id: 1,
              created_at: 100,
              type: 2,
              content: '',
              quota: 5000,
              other: '{}',
            }),
          ],
          page,
          page_size: size,
          total: page === 1 ? size + 1 : -1,
          next_cursor: page === 1 ? '100:30' : undefined,
        },
      },
    }
  })
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const logs = createRoute({
    getParentRoute: () => auth,
    path: '/usage-logs/$section',
    component: () => <UsageLogsTable logCategory='common' />,
    validateSearch: (search: Record<string, unknown>) => search,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([logs])]),
    history: createMemoryHistory({ initialEntries: ['/usage-logs/common'] }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const footer = document.createElement('div')
  document.body.appendChild(footer)
  onTestFinished(() => footer.remove())
  render(
    <QueryClientProvider client={client}>
      <UsageLogsProvider>
        <PageFooterProvider container={footer}>
          <RouterProvider router={router} />
        </PageFooterProvider>
      </UsageLogsProvider>
    </QueryClientProvider>
  )
  const next = await screen.findByRole('button', { name: 'Go to next page' })
  await waitFor(() => expect(next).toBeEnabled())
  await userEvent.click(next)
  await waitFor(() => expect(pages).toHaveLength(2))
  expect(pages[1].get('before')).toBe('100:30')
  await waitFor(() => expect(next).toBeDisabled())
})
