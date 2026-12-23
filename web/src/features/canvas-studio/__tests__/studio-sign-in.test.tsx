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
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { StrictMode, type ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { lastTouchValue } from '@/lib/last-touch'
import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { StudioSignIn } from '../components/studio-sign-in'
import { studioReturnUrl } from '../lib/studio-return-url'

// The layout links home, which needs a router this page has no other use for.
vi.mock('@/features/auth/auth-layout', () => ({
  AuthLayout: (props: { children: ReactNode }) => props.children,
}))

const replace = vi.fn()

function renderPage(props: { codeChallenge?: string; state?: string }) {
  const client = new QueryClient()
  client.setQueryData(STATUS_QUERY_KEY, {})
  return render(
    <StrictMode>
      <QueryClientProvider client={client}>
        <StudioSignIn {...props} />
      </QueryClientProvider>
    </StrictMode>
  )
}

beforeEach(() => {
  // jsdom's Location is read-only.
  const { href, origin, pathname, search, hash } = window.location
  vi.stubGlobal('location', { href, origin, pathname, search, hash, replace })
})

afterEach(() => {
  cleanup()
  replace.mockReset()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('Creation Studio sign-in page', () => {
  it('sends the browser back with one code in the fragment', async () => {
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        data: { code: 'one-time', origin: 'https://canvas.example.com' },
      },
    })
    renderPage({ codeChallenge: 'challenge', state: 'state-1' })
    await waitFor(() =>
      expect(replace).toHaveBeenCalledWith(
        'https://canvas.example.com/#code=one-time&state=state-1'
      )
    )
    expect(post).toHaveBeenCalledTimes(1)
    expect(post).toHaveBeenCalledWith('/api/user/studio/code', {
      code_challenge: 'challenge',
    })
  })

  it('stays on the page when no code is issued, and retries on request', async () => {
    const post = vi
      .spyOn(api, 'post')
      .mockResolvedValue({ data: { success: false, message: 'Nope' } })
    renderPage({ codeChallenge: 'challenge', state: 'state-1' })
    const retry = await screen.findByRole('button', { name: 'Retry' })
    expect(replace).not.toHaveBeenCalled()
    await userEvent.click(retry)
    await waitFor(() => expect(post).toHaveBeenCalledTimes(2))
  })

  it('asks for no code when the link is incomplete', () => {
    const post = vi.spyOn(api, 'post')
    renderPage({ codeChallenge: 'challenge' })
    expect(screen.getByText(/sign-in link is incomplete/)).toBeTruthy()
    expect(post).not.toHaveBeenCalled()
  })

  it('escapes what it puts in the fragment', () => {
    expect(studioReturnUrl('https://c.example', 'a&b', 'x=y')).toBe(
      'https://c.example/#code=a%26b&state=x%3Dy'
    )
  })

  it('does not count an arrival from the studio as a marketing touch', () => {
    expect(
      lastTouchValue({
        hostname: 'corecode.live',
        pathname: '/studio-sign-in',
        search: '',
        referrer: 'https://canvas.example.com/',
      } as Parameters<typeof lastTouchValue>[0])
    ).toBeNull()
  })
})
