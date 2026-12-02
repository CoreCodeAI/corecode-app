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
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { CampaignLinks } from '..'
import type { CampaignLinkStats, CampaignLinksPage } from '../types'

const page: CampaignLinksPage = {
  links: [
    {
      id: 3,
      slug: 'linuxdo-launch',
      source: 'linuxdo',
      medium: 'forum',
      campaign: 'launch',
      content: '',
      term: '',
      target_path: '/',
      note: 'pinned post',
      created_by: 1,
      created_at: 1764633600,
      archived_at: 0,
    },
  ],
  sources: [
    { value: 'linuxdo', label: 'Linux.do', default_medium: 'forum' },
    { value: 'x', label: 'X', default_medium: 'social' },
  ],
  media: [
    { value: 'forum', label: 'forum' },
    { value: 'social', label: 'social' },
  ],
  target_paths: ['/', '/en/'],
  campaigns: ['launch'],
}

const stats: CampaignLinkStats = {
  since: 0,
  registered: 4,
  by_link: [
    {
      key: '3',
      first: { registered: 2, paid: 1, paid_amount: 15 },
      last: { registered: 1, paid: 0, paid_amount: 0 },
    },
  ],
  by_campaign: [],
  by_source: [],
}

function renderPage(role: number) {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'admin', role })
  const get = vi.spyOn(api, 'get').mockImplementation(async (url: string) => ({
    data: {
      success: true,
      data: url === '/api/campaign-links/stats' ? stats : page,
    },
  }))
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: { ...page.links[0], id: 4, slug: 'x-spring' },
    },
  })
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const route = createRoute({
    getParentRoute: () => auth,
    path: '/campaign-links/',
    component: CampaignLinks,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([route])]),
    history: createMemoryHistory({ initialEntries: ['/campaign-links/'] }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return { get, post }
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('picks the source default medium, suggests a short name and creates the link', async () => {
  const user = userEvent.setup()
  const { post } = renderPage(ROLE.ADMIN)

  await user.selectOptions(await screen.findByLabelText('Source'), 'x')
  expect(screen.getByLabelText('Channel type')).toHaveValue('social')
  await user.type(screen.getByLabelText('Campaign'), 'Spring')
  expect(screen.getByLabelText('Short name')).toHaveValue('x-spring')

  await user.click(screen.getByRole('button', { name: 'Create link' }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      '/api/campaign-links',
      expect.objectContaining({
        slug: 'x-spring',
        source: 'x',
        medium: 'social',
        campaign: 'spring',
        target_path: '/',
      }),
      { skipErrorHandler: true }
    )
  )
  expect(await screen.findByText('Link created')).toBeVisible()
})

it('refuses tags another link already carries before asking the server', async () => {
  const user = userEvent.setup()
  const { post } = renderPage(ROLE.ADMIN)

  await user.selectOptions(await screen.findByLabelText('Source'), 'linuxdo')
  await user.type(screen.getByLabelText('Campaign'), 'launch')
  await user.clear(screen.getByLabelText('Short name'))
  await user.type(screen.getByLabelText('Short name'), 'ld-again')

  expect(
    screen.getByText('Another link already carries these tags')
  ).toBeVisible()
  expect(screen.getByRole('button', { name: 'Create link' })).toBeDisabled()
  expect(post).not.toHaveBeenCalled()
})

it('shows the figures only to root', async () => {
  const admin = renderPage(ROLE.ADMIN)
  expect(await screen.findByText('/c/linuxdo-launch')).toBeVisible()
  expect(screen.queryByText('Sign-ups by promotion link')).toBeNull()
  expect(admin.get).not.toHaveBeenCalledWith(
    '/api/campaign-links/stats',
    expect.anything()
  )
  cleanup()
  vi.restoreAllMocks()

  const root = renderPage(ROLE.SUPER_ADMIN)
  expect(await screen.findByText('Sign-ups by promotion link')).toBeVisible()
  await waitFor(() =>
    expect(root.get).toHaveBeenCalledWith('/api/campaign-links/stats', {
      params: { days: 30 },
    })
  )
  expect(await screen.findByText('¥15')).toBeVisible()
})
