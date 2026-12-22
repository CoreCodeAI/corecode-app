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
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import {
  act,
  cleanup,
  render,
  renderHook,
  screen,
  waitFor,
} from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { checkIsActive } from '@/components/layout/lib/url-utils'
import { invalidateModelPricing } from '@/features/model-pricing/api'
import {
  parseSidebarModulesAdmin,
  serializeSidebarModulesAdmin,
} from '@/features/system-settings/maintenance/config'
import {
  MODEL_PRICING_ISSUES_QUERY_KEY,
  type ModelPricingIssue,
} from '@/features/system-settings/models/pricing-issues'
import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { useSidebarConfig } from '../use-sidebar-config'
import { useSidebarData } from '../use-sidebar-data'
import { useSidebarView } from '../use-sidebar-view'

beforeEach(() => {
  vi.stubGlobal('localStorage', {
    getItem: () => null,
    setItem: () => undefined,
    removeItem: () => undefined,
  })
})

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  useAuthStore.getState().auth.reset()
})

function sidebarFor(
  admin?: object,
  user?: object,
  canConfigure = true,
  role: number = ROLE.USER,
  status: object = {}
) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  client.setQueryData(['status'], {
    SidebarModulesAdmin: admin ? JSON.stringify(admin) : '',
    ...status,
  })
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'alice',
    role,
    permissions: { sidebar_settings: canConfigure },
    sidebar_modules: user ? JSON.stringify(user) : '',
  })
  function Wrapper(props: { children: ReactNode }) {
    return (
      <QueryClientProvider client={client}>
        {props.children}
      </QueryClientProvider>
    )
  }
  const result = renderHook(
    () => useSidebarConfig(useSidebarData().navGroups),
    { wrapper: Wrapper }
  )
  return result
}

describe('security sidebar visibility', () => {
  it('old configurations show Security & Access immediately after Profile and keep API Keys', () => {
    // Modules added after the configuration was saved, such as Invitations,
    // are visible by default.
    const { result } = sidebarFor(
      { personal: { enabled: true, personal: true, topup: true } },
      { personal: { enabled: true, personal: true } }
    )
    expect(
      result.current
        .find((group) => group.id === 'personal')
        ?.items.map((item) => item.title)
    ).toEqual([
      'Wallet',
      'Invitations',
      'Profile',
      'Security & Access',
      'Submit a ticket',
    ])
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'API Keys')
    ).toBe(true)
  })
  it.each([
    [{ personal: { enabled: true, security: false } }, undefined],
    [{ personal: { enabled: false } }, { personal: { security: true } }],
    [undefined, { personal: { enabled: true, security: false } }],
    [undefined, { personal: { enabled: false } }],
  ])(
    'admin or user disablement hides Security & Access (%j, %j)',
    (admin, user) => {
      const { result } = sidebarFor(admin, user)
      expect(
        result.current
          .flatMap((group) => group.items)
          .some((item) => item.title === 'Security & Access')
      ).toBe(false)
    }
  )
  it('users without sidebar configuration permission retain the admin view', () => {
    const { result } = sidebarFor(
      undefined,
      { personal: { security: false } },
      false
    )
    expect(
      result.current
        .flatMap((group) => group.items)
        .some((item) => item.title === 'Security & Access')
    ).toBe(true)
  })
})

describe('managed wallet sidebar', () => {
  it('hides Invitations from a user whose inviter manages their wallet', () => {
    const { result, rerender } = sidebarFor()
    const personalTitles = () =>
      result.current
        .find((group) => group.id === 'personal')
        ?.items.map((item) => item.title)
    expect(personalTitles()).toContain('Invitations')

    act(() => {
      const { user, setUser } = useAuthStore.getState().auth
      if (user) setUser({ ...user, managed_wallet: true })
    })
    rerender()
    expect(personalTitles()).toEqual([
      'Wallet',
      'Profile',
      'Security & Access',
      'Submit a ticket',
    ])
  })
})

describe('audit log sidebar entry', () => {
  it('admin settings default Audit Logs to visible and preserve its independent toggle when saved', () => {
    const config = parseSidebarModulesAdmin(
      '{"console":{"enabled":true,"log":true}}'
    )
    expect(config.console.audit).toBe(true)
    config.console.audit = false
    const saved = parseSidebarModulesAdmin(serializeSidebarModulesAdmin(config))
    const { result } = sidebarFor(saved)
    const titles = result.current
      .flatMap((group) => group.items)
      .map((item) => item.title)
    expect(titles).not.toContain('Audit Logs')
    expect(titles).toContain('Usage Logs')
  })

  it('legacy configurations show a separate Audit Logs link immediately after Usage Logs', () => {
    const { result } = sidebarFor(
      { console: { enabled: true, log: true } },
      { console: { enabled: true, log: true } }
    )
    const items =
      result.current.find((group) => group.id === 'general')?.items ?? []
    const usageIndex = items.findIndex((item) => item.title === 'Usage Logs')
    expect(items[usageIndex + 1]).toMatchObject({
      title: 'Audit Logs',
      url: '/usage-logs/audit',
    })
    const selected = items.filter((item) =>
      checkIsActive('/usage-logs/audit', item)
    )
    expect(selected.map((item) => item.title)).toEqual(['Audit Logs'])
  })

  it.each([
    [{ console: { enabled: true, audit: false } }, undefined],
    [{ console: { enabled: false } }, { console: { audit: true } }],
    [undefined, { console: { enabled: true, audit: false } }],
    [undefined, { console: { enabled: false } }],
  ])(
    'admin and personal visibility rules can hide Audit Logs (%j, %j)',
    (admin, user) => {
      const { result } = sidebarFor(admin, user)
      expect(
        result.current
          .flatMap((group) => group.items)
          .some((item) => item.title === 'Audit Logs')
      ).toBe(false)
    }
  )

  it('hiding Usage Logs does not hide the independently configured Audit Logs entry', () => {
    const { result } = sidebarFor({ console: { enabled: true, log: false } })
    const titles = result.current
      .flatMap((group) => group.items)
      .map((item) => item.title)
    expect(titles).not.toContain('Usage Logs')
    expect(titles).toContain('Audit Logs')
  })
})

describe('customer sidebar defaults', () => {
  const titlesOf = (result: { current: { items: { title: string }[] }[] }) =>
    result.current.flatMap((group) => group.items).map((item) => item.title)

  it('hides Task Logs for a customer with no saved sidebar preferences', () => {
    const { result } = sidebarFor()
    expect(titlesOf(result)).not.toContain('Task Logs')
  })

  it('keeps Audit Logs, Usage Logs and API Keys visible for a customer', () => {
    const { result } = sidebarFor()
    expect(titlesOf(result)).toEqual(
      expect.arrayContaining(['Audit Logs', 'Usage Logs', 'API Keys'])
    )
  })

  it('names the model dashboard Usage analytics for a customer', () => {
    const { result } = sidebarFor()
    expect(titlesOf(result)).toContain('Usage analytics')
    expect(titlesOf(result)).not.toContain('Dashboard')
  })

  it('shows Task Logs to a customer who turned the module on in their own settings', () => {
    const { result } = sidebarFor(undefined, {
      console: { enabled: true, task: true },
    })
    expect(titlesOf(result)).toContain('Task Logs')
  })

  it('still lets the administrator switch Task Logs off for everyone', () => {
    const { result } = sidebarFor(
      { console: { enabled: true, task: false, midjourney: false } },
      { console: { enabled: true, task: true } }
    )
    expect(titlesOf(result)).not.toContain('Task Logs')
  })

  it('shows Service Status to a customer under an admin layout saved before it existed', () => {
    const { result } = sidebarFor({
      console: { enabled: true, detail: true, token: true, log: true },
    })
    expect(titlesOf(result)).toContain('Service Status')
  })

  it('hides Service Status when the administrator or the customer turns it off', () => {
    const adminOff = sidebarFor({ console: { enabled: true, status: false } })
    expect(titlesOf(adminOff.result)).not.toContain('Service Status')
    const userOff = sidebarFor(undefined, {
      console: { enabled: true, status: false },
    })
    expect(titlesOf(userOff.result)).not.toContain('Service Status')
  })

  it('hides Pelican Test only when the administrator or the customer turns it off', () => {
    const legacy = sidebarFor({ console: { enabled: true, log: true } })
    expect(titlesOf(legacy.result)).toContain('Pelican Test')
    const adminOff = sidebarFor({ console: { enabled: true, pelican: false } })
    expect(titlesOf(adminOff.result)).not.toContain('Pelican Test')
    const userOff = sidebarFor(undefined, {
      console: { enabled: true, pelican: false },
    })
    expect(titlesOf(userOff.result)).not.toContain('Pelican Test')
  })

  it('leaves an administrator the full view with Task Logs and Dashboard', () => {
    const { result } = sidebarFor(undefined, undefined, true, ROLE.ADMIN)
    expect(titlesOf(result)).toEqual(
      expect.arrayContaining(['Task Logs', 'Dashboard'])
    )
    expect(titlesOf(result)).not.toContain('Usage analytics')
  })
})

describe('invoice center entry', () => {
  it('appears under Personal after Wallet once invoicing is on', () => {
    const { result } = sidebarFor(undefined, undefined, true, ROLE.USER, {
      invoice_enabled: true,
    })
    const personal = result.current.find((group) => group.id === 'personal')
    const urls = personal?.items.map((item) => ('url' in item ? item.url : ''))
    expect(urls?.slice(0, 2)).toEqual(['/wallet', '/invoice'])
  })

  it('stays hidden while invoicing is off', () => {
    const { result } = sidebarFor()
    const urls = result.current.flatMap((group) =>
      group.items.map((item) => ('url' in item ? item.url : ''))
    )
    expect(urls).not.toContain('/invoice')
  })
})

describe('sidebar group order', () => {
  it('puts Chat after Personal so the console groups come first', () => {
    const { result } = sidebarFor()
    expect(result.current.map((group) => group.id)).toEqual([
      'general',
      'personal',
      'chat',
      'admin',
    ])
  })

  it('puts daily operations first in Admin, then the rest in their usual order', () => {
    const { result } = sidebarFor()
    const admin = result.current.find((group) => group.id === 'admin')
    expect(
      admin?.items.map((item) => ('url' in item ? item.url : item.title))
    ).toEqual([
      '/site-insights',
      '/campaign-links',
      '/risk-control',
      '/feedback-admin',
      '/enterprise-applications',
      '/topups',
      '/invoice-management',
      '/users',
      '/affiliates',
      '/redemption-codes',
      '/channels',
      '/models/metadata',
      '/subscriptions',
      '/system-info',
      '/task-plugins',
      '/request-processing',
      '/system-settings/site',
    ])
  })
})

describe('model pricing badge', () => {
  function issue(modelName: string, pluginKey: string): ModelPricingIssue {
    return {
      model_name: modelName,
      plugin_key: pluginKey,
      plugin_name: pluginKey,
      reason: 'unconfigured',
    }
  }

  /** Lists the sidebar entries of the current view that carry a badge. */
  function BadgedEntries() {
    const { navGroups } = useSidebarView()
    const entries = navGroups
      .flatMap((group) => group.items)
      .flatMap((item) => [item, ...(item.items ?? [])])
      .filter((item) => item.badge)
    return (
      <ul aria-label='Badged entries'>
        {entries.map((item) => (
          <li key={item.title}>{`${item.title}: ${item.badge}`}</li>
        ))}
      </ul>
    )
  }

  async function renderSidebar(
    path: string,
    role: number,
    issues: () => ModelPricingIssue[]
  ) {
    const get = vi.spyOn(api, 'get').mockImplementation(async (url) => ({
      data: {
        success: true,
        data: url === '/api/option/model_pricing/issues' ? issues() : {},
      },
    }))
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    client.setQueryData(['status'], { SidebarModulesAdmin: '' })
    useAuthStore.getState().auth.setUser({ id: 1, username: 'root', role })
    const router = createRouter({
      routeTree: createRootRoute({ component: BadgedEntries }),
      history: createMemoryHistory({ initialEntries: [path] }),
    })
    await router.load()
    render(
      <QueryClientProvider client={client}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    )
    return { client, get }
  }

  function badgedEntries() {
    return screen
      .getByRole('list', { name: 'Badged entries' })
      .querySelectorAll('li')
  }

  it('counts each task model once on the System Settings entry of the main sidebar', async () => {
    await renderSidebar('/dashboard/overview', ROLE.SUPER_ADMIN, () => [
      issue('kling-v3', 'kling'),
      issue('shared-video', 'alpha'),
      issue('shared-video', 'beta'),
    ])

    expect(await screen.findByText('System Settings: 2')).toBeInTheDocument()
    expect(badgedEntries()).toHaveLength(1)
  })

  it('inside System Settings shows the count on Billing & Payment and Model Pricing', async () => {
    await renderSidebar('/system-settings/site', ROLE.SUPER_ADMIN, () => [
      issue('kling-v3', 'kling'),
    ])

    expect(await screen.findByText('Model Pricing: 1')).toBeInTheDocument()
    expect(screen.getByText('Billing & Payment: 1')).toBeInTheDocument()
    expect(badgedEntries()).toHaveLength(2)
  })

  it('follows plugin changes and saved prices without a page reload', async () => {
    let issues = [issue('kling-v3', 'kling')]
    const { client } = await renderSidebar(
      '/dashboard/overview',
      ROLE.SUPER_ADMIN,
      () => issues
    )
    await screen.findByText('System Settings: 1')

    // A plugin action refreshes the count it may have changed.
    issues = [issue('kling-v3', 'kling'), issue('vidu-q3', 'vidu')]
    await act(() =>
      client.invalidateQueries({ queryKey: MODEL_PRICING_ISSUES_QUERY_KEY })
    )
    expect(await screen.findByText('System Settings: 2')).toBeInTheDocument()

    // Every pricing save runs this invalidation.
    issues = []
    await act(() => invalidateModelPricing(client))
    await waitFor(() => expect(badgedEntries()).toHaveLength(0))
  })

  it('never asks for the count below the super administrator role', async () => {
    const { get } = await renderSidebar(
      '/dashboard/overview',
      ROLE.ADMIN,
      () => [issue('kling-v3', 'kling')]
    )

    expect(
      await screen.findByRole('list', { name: 'Badged entries' })
    ).toBeInTheDocument()
    expect(get).not.toHaveBeenCalledWith('/api/option/model_pricing/issues')
    expect(badgedEntries()).toHaveLength(0)
  })
})
