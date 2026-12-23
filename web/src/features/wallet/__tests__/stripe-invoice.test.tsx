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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { BillingHistoryDialog } from '@/features/wallet/components/dialogs/billing-history-dialog'
import { countryOptions } from '@/features/wallet/lib/stripe-invoice'
import { api } from '@/lib/api'
import { createAppQueryClient } from '@/lib/query-client'

const ORDERS = {
  data: {
    success: true,
    data: {
      total: 4,
      items: [
        ['ref-paid', 'success', 'stripe'],
        ['ref-refunded', 'refunded', 'stripe'],
        ['ref-open', 'pending', 'stripe'],
        ['ref-epay', 'success', 'epay'],
      ].map(([tradeNo, status, provider], id) => ({
        id,
        status,
        amount: 10,
        money: 10,
        trade_no: tradeNo,
        payment_method: provider === 'stripe' ? 'stripe_card' : 'alipay',
        payment_provider: provider,
        create_time: 1,
      })),
    },
  },
}

const ISSUED = {
  data: {
    success: true,
    data: { url: 'https://pay.stripe.com/invoice/x/pdf', number: 'CC-0001' },
  },
}

const LAST_BUYER = {
  name: 'Example GmbH',
  tax_id: 'DE123456789',
  country: 'DE',
  line1: 'Hauptstr. 1',
  line2: '',
  city: 'Berlin',
  state: '',
  postal_code: '10115',
}

async function openInvoice(answer: unknown) {
  const user = userEvent.setup()
  const get = vi
    .spyOn(api, 'get')
    .mockImplementation((url: string) =>
      Promise.resolve(url === '/api/user/topup/invoice' ? answer : ORDERS)
    )
  render(
    <QueryClientProvider client={createAppQueryClient()}>
      <BillingHistoryDialog open onOpenChange={vi.fn()} />
    </QueryClientProvider>
  )
  await screen.findByText('ref-paid')
  // Only the paid Stripe order offers an invoice.
  await user.click(screen.getByRole('button', { name: 'Invoice' }))
  return { user, get }
}

afterEach(() => {
  vi.restoreAllMocks()
})

it('downloads an invoice that is already issued', async () => {
  const { get } = await openInvoice(ISSUED)

  // Base UI gives a link rendered by Button the button role.
  const download = await screen.findByText('Download PDF')
  expect(download.closest('a')).toHaveAttribute(
    'href',
    'https://pay.stripe.com/invoice/x/pdf'
  )
  expect(get).toHaveBeenCalledWith('/api/user/topup/invoice', {
    params: { trade_no: 'ref-paid' },
  })
  expect(
    screen.queryByRole('button', { name: 'Issue invoice' })
  ).not.toBeInTheDocument()
})

it('asks for the buyer, then issues the invoice and offers its PDF', async () => {
  const { user } = await openInvoice({
    data: { success: true, data: { url: '', buyer: null } },
  })
  const post = vi.spyOn(api, 'post').mockResolvedValue(ISSUED)
  const submit = await screen.findByRole('button', { name: 'Issue invoice' })

  await user.click(submit)
  expect(
    await screen.findByText('Enter the company or individual name')
  ).toBeVisible()
  expect(screen.getByLabelText(/^Country or region/)).toBeInvalid()
  expect(post).not.toHaveBeenCalled()

  await user.type(
    screen.getByLabelText(/^Company or individual name/),
    ' Example GmbH '
  )
  await user.selectOptions(screen.getByLabelText(/^Country or region/), 'DE')
  await user.type(screen.getByLabelText(/^Street address/), 'Hauptstr. 1')
  await user.click(submit)

  expect(await screen.findByText('Download PDF')).toBeVisible()
  expect(post).toHaveBeenCalledWith('/api/user/topup/invoice', {
    trade_no: 'ref-paid',
    name: 'Example GmbH',
    tax_id: '',
    country: 'DE',
    line1: 'Hauptstr. 1',
    line2: '',
    city: '',
    state: '',
    postal_code: '',
  })
})

it('starts from the last buyer and keeps the form when issuing fails', async () => {
  const { user } = await openInvoice({
    data: { success: true, data: { url: '', buyer: LAST_BUYER } },
  })
  vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: false, message: 'Failed to load the invoice' },
  })
  const name = await screen.findByLabelText(/^Company or individual name/)
  expect(name).toHaveValue('Example GmbH')
  expect(screen.getByLabelText(/^Country or region/)).toHaveValue('DE')

  const submit = screen.getByRole('button', { name: 'Issue invoice' })
  await user.click(submit)

  await waitFor(() => expect(submit).toBeEnabled())
  expect(name).toHaveValue('Example GmbH')
  expect(screen.queryByText('Download PDF')).not.toBeInTheDocument()
})

it('says why an order cannot have an invoice instead of showing the form', async () => {
  await openInvoice({
    data: {
      success: false,
      message: 'This order is already in an invoice application',
    },
  })

  expect(
    await screen.findByText('This order is already in an invoice application')
  ).toBeVisible()
  expect(
    screen.queryByRole('button', { name: 'Issue invoice' })
  ).not.toBeInTheDocument()
})

it.each(['en', 'zh-CN', 'zh-TW', 'fr', 'ru', 'ja', 'vi', 'ko'])(
  'names every country in %s',
  (locale) => {
    const options = countryOptions(locale)
    expect(new Set(options.map((option) => option.value)).size).toBe(
      options.length
    )
    expect(options.filter((option) => option.label === option.value)).toEqual(
      []
    )
  }
)
