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
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { UserQuotaDialog } from '../user-quota-dialog'
import { UsersProvider } from '../users-provider'

const USER_ID = 3163

// The contract rate is 10% and the site's tier for 5000 is 7%, as on
// production for this enterprise; the server quotes the higher one. `price`
// is the site's yuan per quota dollar from /api/status.
function mockServer(price = 1) {
  vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    if (url === '/api/status') {
      return { data: { success: true, data: { price } } }
    }
    if (url === '/api/verify/methods') {
      return {
        data: {
          success: true,
          data: {
            scope: 'admin.user.topup.offline',
            methods: [{ method: '2fa', available: true }],
            oauth_providers: [],
            password_encryption_enabled: false,
          },
        },
      }
    }
    if (url === `/api/user/${USER_ID}/contract-bonus`) {
      return { data: { success: true, data: { user_id: USER_ID, rate: 0.1 } } }
    }
    if (url === '/api/user/topup/offline/quote') {
      const params = (config?.params ?? {}) as { amount?: number }
      const amount = Number(params.amount)
      return {
        data: {
          success: true,
          data: {
            user_id: USER_ID,
            amount,
            contract_rate: 0.1,
            site_rate: 0.07,
            rate: 0.1,
            bonus: Math.floor(amount * 0.1),
          },
        },
      }
    }
    return { data: { success: true, data: [] } }
  })
}

function renderDialog(onSuccess = vi.fn()) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <UsersProvider>
        <UserQuotaDialog
          open
          onOpenChange={() => {}}
          userId={USER_ID}
          currentQuota={0}
          onSuccess={onSuccess}
        />
      </UsersProvider>
    </QueryClientProvider>
  )
  return onSuccess
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('an offline order shows the contract rate and what the wallet receives', async () => {
  mockServer()
  renderDialog()
  await userEvent.click(screen.getByRole('button', { name: 'Offline order' }))
  const rate = await screen.findByText('Contract bonus rate')
  await waitFor(() => expect(rate.nextElementSibling).toHaveTextContent('10%'))
  expect(screen.getByRole('button', { name: 'Record order' })).toBeDisabled()

  await userEvent.type(screen.getByLabelText('Money received (CNY)'), '5000')

  const credited = screen.getByText('Credited').nextElementSibling
  await waitFor(() => expect(credited).toHaveTextContent('$5,500'))
  expect(screen.getByText('Bonus (10%)').nextElementSibling).toHaveTextContent(
    '+$500'
  )
  expect(screen.getByRole('button', { name: 'Record order' })).toBeEnabled()
})

it('recording an offline order sends the quoted bonus with a proof bound to the same payment', async () => {
  mockServer()
  const post = vi.spyOn(api, 'post').mockImplementation(async (url) => {
    if (url === '/api/verify') {
      return {
        data: {
          success: true,
          data: {
            proof_token: 'offline-proof',
            method: '2fa',
            scope: 'admin.user.topup.offline',
            expires_at: Math.floor(Date.now() / 1000) + 60,
          },
        },
      }
    }
    return { data: { success: true, data: { id: 1 } } }
  })
  const onSuccess = renderDialog()
  await userEvent.click(screen.getByRole('button', { name: 'Offline order' }))
  await userEvent.type(screen.getByLabelText('Money received (CNY)'), '5000')
  const record = screen.getByRole('button', { name: 'Record order' })
  await waitFor(() => expect(record).toBeEnabled())
  await userEvent.click(record)

  await userEvent.type(
    await screen.findByLabelText('Authenticator code or backup code'),
    '123456'
  )
  await userEvent.click(screen.getByRole('button', { name: 'Verify' }))

  await waitFor(() => expect(onSuccess).toHaveBeenCalled())
  const verifyCall = post.mock.calls.find(([url]) => url === '/api/verify')
  const recordCall = post.mock.calls.find(
    ([url]) => url === '/api/user/topup/offline'
  )
  const verifyBody = verifyCall?.[1] as
    | { context: Record<string, unknown> }
    | undefined
  const context = verifyBody?.context ?? {}
  expect(context).toEqual({
    user_id: USER_ID,
    money: 5000,
    amount: 5000,
    bonus: 500,
    paid_at: expect.any(Number),
    backfill: false,
  })
  expect(context.paid_at as number).toBeLessThan(Date.now() / 1000)
  expect(recordCall?.[1]).toEqual(context)
  expect(recordCall?.[2]).toEqual(
    expect.objectContaining({
      headers: { 'X-Security-Proof': 'offline-proof' },
      singleUseAuthorization: true,
    })
  )
})

it('the money received buys quota dollars at the site price', async () => {
  mockServer(2)
  renderDialog()
  await userEvent.click(screen.getByRole('button', { name: 'Offline order' }))
  await userEvent.type(screen.getByLabelText('Money received (CNY)'), '5000')

  const bought = screen.getByText('Amount bought').nextElementSibling
  await waitFor(() => expect(bought).toHaveTextContent('$2,500'))
  expect(screen.getByText('Credited').nextElementSibling).toHaveTextContent(
    '$2,750'
  )
})
