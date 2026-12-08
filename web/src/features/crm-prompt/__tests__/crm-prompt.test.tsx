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
import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { createAppQueryClient } from '@/lib/query-client'
import { useAuthStore } from '@/stores/auth-store'

import { requestCrmPromptCheck } from '../check'
import { CrmPrompt } from '../components/crm-prompt'

const TITLE = 'Add your dedicated account manager for more discount offers!'

type PromptState = { pending: boolean; done: boolean }

// Answers the prompt's three endpoints; state is what the next read returns.
function stubServer(initial: PromptState) {
  const server = { state: initial, posts: [] as [string, unknown][] }
  vi.spyOn(api, 'get').mockImplementation(async (url: string) => {
    if (url !== '/api/user/crm-prompt') throw new Error(`unexpected GET ${url}`)
    return { data: { success: true, data: server.state } }
  })
  vi.spyOn(api, 'post').mockImplementation(
    async (url: string, body?: unknown) => {
      server.posts.push([url, body])
      return { data: { success: true } }
    }
  )
  return server
}

function renderPrompt() {
  return render(
    <QueryClientProvider client={createAppQueryClient()}>
      <CrmPrompt />
    </QueryClientProvider>
  )
}

beforeEach(() => {
  window.localStorage.clear()
  useAuthStore.getState().auth.setUser({ id: 7, username: 'customer', role: 1 })
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('a pending lead sees the QR code once and the showing is reported', async () => {
  const server = stubServer({ pending: true, done: false })
  renderPrompt()

  expect(await screen.findByRole('dialog', { name: TITLE })).toBeVisible()
  expect(
    screen.getByRole('img', { name: 'Account manager WeChat QR code' })
  ).toHaveAttribute('src', '/account-manager-qr.jpg')
  await waitFor(() =>
    expect(server.posts).toEqual([['/api/user/crm-prompt/shown', {}]])
  )

  await userEvent.setup().keyboard('{Escape}')
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())

  // Closed counts as shown: a later visit does not even ask the server.
  cleanup()
  const get = vi.mocked(api.get)
  get.mockClear()
  renderPrompt()
  await act(async () => {})
  expect(get).not.toHaveBeenCalled()
  expect(screen.queryByRole('dialog')).toBeNull()
})

it('an invalid WeChat ID is refused in place and a valid one is sent trimmed', async () => {
  const server = stubServer({ pending: true, done: false })
  const success = vi.spyOn(toast, 'success')
  renderPrompt()
  const user = userEvent.setup()
  const input = await screen.findByRole('textbox', {
    name: /WeChat ID so we can serve you better/,
  })

  await user.type(input, 'a b')
  await user.click(screen.getByRole('button', { name: 'Confirm' }))
  expect(screen.getByText('Enter a valid WeChat ID')).toBeVisible()
  expect(input).toHaveAttribute('aria-invalid', 'true')
  expect(server.posts.map(([url]) => url)).not.toContain(
    '/api/user/crm-prompt/wechat'
  )

  await user.clear(input)
  await user.type(input, '  wxid_customer ')
  await user.click(screen.getByRole('button', { name: 'Confirm' }))
  await waitFor(() =>
    expect(server.posts).toContainEqual([
      '/api/user/crm-prompt/wechat',
      { wechat_id: 'wxid_customer' },
    ])
  )
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  expect(success).toHaveBeenCalledWith(
    'Thanks! Your account manager will add you soon.'
  )
})

it('a customer who becomes a lead during the visit sees the prompt when a flow asks', async () => {
  const server = stubServer({ pending: false, done: false })
  renderPrompt()
  await waitFor(() => expect(api.get).toHaveBeenCalledTimes(1))
  expect(screen.queryByRole('dialog')).toBeNull()

  server.state = { pending: true, done: false }
  act(() => requestCrmPromptCheck())
  expect(await screen.findByRole('dialog', { name: TITLE })).toBeVisible()
})

it('a prompt the server already ended is never shown and stops later reads', async () => {
  stubServer({ pending: false, done: true })
  renderPrompt()
  await waitFor(() =>
    expect(window.localStorage.getItem('corecode_crm_prompt_done:7')).toBe('1')
  )
  expect(screen.queryByRole('dialog')).toBeNull()
  act(() => requestCrmPromptCheck())
  await act(async () => {})
  expect(api.get).toHaveBeenCalledTimes(1)
})
