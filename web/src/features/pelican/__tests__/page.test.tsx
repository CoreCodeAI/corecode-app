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
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import { Children, isValidElement, type ReactNode } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { Pelican } from '..'
import { getPelicanData, getPelicanRun } from '../api'
import type { PelicanData, PelicanRun } from '../types'

const navigate = vi.fn()
let searchParams: { group?: string } = {}

// jsdom has no IntersectionObserver; the drawing row's carousel needs one.
// Every observed element reports itself in view, so cards load their artwork.
class IntersectionObserverMock {
  constructor(private readonly callback: IntersectionObserverCallback) {}
  observe(target: Element) {
    queueMicrotask(() =>
      this.callback(
        [
          {
            target,
            isIntersecting: true,
            intersectionRatio: 1,
          } as unknown as IntersectionObserverEntry,
        ],
        this as unknown as IntersectionObserver
      )
    )
  }
  unobserve() {}
  disconnect() {}
  takeRecords() {
    return []
  }
}
vi.stubGlobal('IntersectionObserver', IntersectionObserverMock)

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => navigate,
  useSearch: () => searchParams,
}))

// Like the real layout, render only the slot children and drop anything else.
vi.mock('@/components/layout', () => {
  const Title = (props: { children: ReactNode }) => <h1>{props.children}</h1>
  const Actions = (props: { children: ReactNode }) => (
    <div>{props.children}</div>
  )
  const Content = (props: { children: ReactNode }) => (
    <div>{props.children}</div>
  )
  const slots = new Set<unknown>([Title, Actions, Content])
  return {
    SectionPageLayout: Object.assign(
      (props: { children: ReactNode }) => (
        <div>
          {Children.toArray(props.children).filter(
            (node) => isValidElement(node) && slots.has(node.type)
          )}
        </div>
      ),
      { Title, Actions, Content }
    ),
  }
})

vi.mock('@/components/dialog', () => ({
  Dialog: (props: {
    open: boolean
    title?: ReactNode
    children?: ReactNode
  }) =>
    props.open ? (
      <div role='dialog'>
        {props.title}
        {props.children}
      </div>
    ) : null,
}))

vi.mock('../api', () => ({
  PELICAN_QUERY_KEY: ['pelican'],
  getPelicanData: vi.fn(),
  getPelicanRun: vi.fn(),
  pelicanRunQueryKey: (slug: string, file: string) => [
    'pelican',
    'run',
    slug,
    file,
  ],
}))

const NOW = Date.UTC(2026, 10, 30, 8) / 1000

function makeRun(at: number, ok: boolean): PelicanRun {
  return {
    at,
    model: 'gpt-6.2-sol',
    ok,
    out: 1200,
    reasoning: null,
    s: 92.9,
    ttft: 1.2,
    finish: 'stop',
    file: `20261130T083000Z.html`,
    bytes: 24_000,
    error: ok ? null : 'The answer was cut off.',
  }
}

function makeData(): PelicanData {
  const runs = Array.from({ length: 25 }, (_, index) =>
    makeRun(NOW - (25 - index) * 1800, index % 5 !== 0)
  )
  return {
    updated: NOW - 60,
    interval: 1800,
    groups: [
      { slug: 'gpt', name: 'GPT', model: 'gpt-6.2-sol', runs },
      { slug: 'fuli', name: 'GPT Fuli', model: 'gpt-6.1-sol', runs: [] },
    ],
  }
}

function renderPage() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  return render(
    <QueryClientProvider client={client}>
      <Pelican />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  searchParams = {}
  vi.mocked(getPelicanRun).mockResolvedValue('<svg></svg>')
})

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

it('shows the empty state while no data file exists', async () => {
  vi.mocked(getPelicanData).mockResolvedValue({
    updated: 0,
    interval: 1800,
    groups: [],
  })

  renderPage()

  expect(
    await screen.findByText(
      'No runs yet. The first drawing appears after the next scheduled test.'
    )
  ).toBeInTheDocument()
  expect(
    screen.getByRole('heading', { name: 'Pelican Test' })
  ).toBeInTheDocument()
  expect(screen.queryByRole('tab')).not.toBeInTheDocument()
})

it('lists every group with its latest drawings', async () => {
  vi.mocked(getPelicanData).mockResolvedValue(makeData())

  renderPage()

  expect(
    await screen.findByRole('heading', { name: 'GPT' })
  ).toBeInTheDocument()
  expect(
    screen.getByText(/Look at several pieces before comparing/)
  ).toBeInTheDocument()
  expect(screen.getByRole('heading', { name: 'GPT Fuli' })).toBeInTheDocument()
  // Each group names its own model: GPT 福利 draws with a different one.
  expect(screen.getByText('gpt-6.1-sol')).toBeInTheDocument()
  expect(screen.getByText(/20 items/)).toBeInTheDocument()
  expect(
    screen.getByText('20 of the last 25 runs succeeded')
  ).toBeInTheDocument()
  expect(screen.getAllByText(/92.9s/).length).toBeGreaterThan(0)

  const cards = screen.getAllByRole('button', {
    name: /Open the drawing from/,
  })
  expect(cards).toHaveLength(20)
  expect(screen.getAllByRole('group', { name: 'Run history' })).toHaveLength(1)
  expect(screen.getByText('No run yet')).toBeInTheDocument()
})

it('opens the enlarged view from a card', async () => {
  vi.mocked(getPelicanData).mockResolvedValue(makeData())

  renderPage()

  const cards = await screen.findAllByRole('button', {
    name: /Open the drawing from/,
  })
  fireEvent.click(cards[0])

  const dialog = await screen.findByRole('dialog')
  expect(dialog).toHaveTextContent('GPT')
  await waitFor(() => {
    expect(screen.getByRole('dialog')).toHaveTextContent('Output tokens')
  })
})

it('keeps the selected group in the URL', async () => {
  vi.mocked(getPelicanData).mockResolvedValue(makeData())

  renderPage()

  fireEvent.click(await screen.findByRole('tab', { name: /GPT Fuli/ }))

  expect(navigate).toHaveBeenCalledWith(
    expect.objectContaining({
      to: '/pelican',
      search: expect.any(Function),
    })
  )
})
