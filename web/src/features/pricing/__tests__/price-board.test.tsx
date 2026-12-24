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
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { PriceBoard } from '../components/price-board'
import { availablePriceCurrencies, priceMoney } from '../lib/price-currency'
import type { PricingModel } from '../types'

const GROUP = 'Claude 满血'

const opus: PricingModel = {
  id: 1,
  model_name: 'claude-opus-5-5',
  quota_type: 0,
  model_ratio: 2,
  completion_ratio: 5,
  cache_ratio: 0.05,
  create_cache_ratio: 1.25,
  enable_groups: [GROUP],
  group_ratio: { [GROUP]: 1.5 },
}

afterEach(cleanup)

function boardControls() {
  return {
    search: '',
    onSearchChange: vi.fn(),
    sort: 'input' as const,
    onSortChange: vi.fn(),
  }
}

function renderBoard(price: number, rate: number, onModelClick = vi.fn()) {
  render(
    <PriceBoard
      models={[opus]}
      groupRatio={{ [GROUP]: 1.5 }}
      usableGroup={{ [GROUP]: '仅限 Claude Code CLI 使用' }}
      priceRate={price}
      usdExchangeRate={rate}
      {...boardControls()}
      onModelClick={onModelClick}
    />
  )
  return onModelClick
}

function desktopRow() {
  const table = screen.getByRole('table')
  return within(table).getByRole('row', { name: /claude-opus-5-5/ })
}

it('lists group prices in CNY against the struck official price', () => {
  renderBoard(1, 6.8)

  const row = desktopRow()
  expect(within(row).getByText('¥6')).toBeVisible()
  expect(within(row).getByText('Official ¥27.2')).toBeVisible()
  expect(within(row).getByText('Save 78%')).toBeVisible()
  expect(screen.getByText('仅限 Claude Code CLI 使用')).toBeVisible()
})

it('shows a lone group without a picker or its ratio', () => {
  renderBoard(1, 6.8)

  expect(screen.queryByRole('radiogroup')).not.toBeInTheDocument()
  expect(screen.getByText(GROUP)).toBeVisible()
  expect(screen.getByText('2.2 of official price')).toBeVisible()
  expect(screen.queryByText(/ratio/)).not.toBeInTheDocument()
})

it('lets the customer pick between several groups', async () => {
  const cheap = 'Claude 特价'
  render(
    <PriceBoard
      models={[{ ...opus, enable_groups: [GROUP, cheap] }]}
      groupRatio={{ [GROUP]: 1.5, [cheap]: 1 }}
      usableGroup={{ [GROUP]: '', [cheap]: '' }}
      priceRate={1}
      usdExchangeRate={6.8}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  // The dearest group lists first and is the one selected until another is picked.
  const groupRadio = screen.getByRole('radio', { name: new RegExp(GROUP) })
  expect(groupRadio).toHaveAttribute('aria-checked', 'true')
  expect(within(desktopRow()).getByText('¥6')).toBeVisible()

  await userEvent
    .setup()
    .click(screen.getByRole('radio', { name: new RegExp(cheap) }))
  expect(within(desktopRow()).getByText('¥4')).toBeVisible()
})

it('claims no saving when the group price is above the official price', () => {
  renderBoard(7.3, 7.3)
  expect(within(desktopRow()).queryByText(/Save/)).not.toBeInTheDocument()
})

it('opens the model details from the model name', async () => {
  const onModelClick = renderBoard(1, 6.8)
  await userEvent.setup().click(
    within(screen.getByRole('table')).getByRole('button', {
      name: 'claude-opus-5-5',
    })
  )
  expect(onModelClick).toHaveBeenCalledWith('claude-opus-5-5')
})

it('lists models from cheapest to most expensive', () => {
  render(
    <PriceBoard
      models={[
        opus,
        { ...opus, id: 2, model_name: 'claude-haiku-5-5', model_ratio: 0.1 },
        { ...opus, id: 3, model_name: 'claude-fable-5-1', model_ratio: 5 },
      ]}
      groupRatio={{ [GROUP]: 1.5 }}
      usableGroup={{ [GROUP]: '' }}
      priceRate={1}
      usdExchangeRate={6.8}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  const names = within(screen.getByRole('table'))
    .getAllByRole('row')
    .slice(1)
    .map((row) => within(row).getAllByRole('button')[0].textContent)
  expect(names).toEqual([
    'claude-haiku-5-5',
    'claude-opus-5-5',
    'claude-fable-5-1',
  ])
})

it('puts Claude first and selects it even when another pool is cheaper', () => {
  const gpt: PricingModel = {
    ...opus,
    id: 9,
    model_name: 'gpt-6-luna',
    enable_groups: ['GPT'],
  }
  render(
    <PriceBoard
      models={[opus, gpt]}
      groupRatio={{ [GROUP]: 1.9, GPT: 0.8 }}
      usableGroup={{ [GROUP]: '仅限 Claude Code CLI 使用', GPT: '' }}
      claudeCodeOnlyGroups={[GROUP]}
      priceRate={1}
      usdExchangeRate={6.8}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  const radios = screen.getAllByRole('radio')
  expect(radios[0]).toHaveAccessibleName(new RegExp(GROUP))
  expect(radios[0]).toHaveAttribute('aria-checked', 'true')
  expect(within(radios[0]).getByText('Claude Code')).toBeVisible()
  expect(screen.getByText('Claude, made for Claude Code')).toBeVisible()
  expect(screen.getByText('OpenAI')).toBeVisible()
})

it('badges only the Claude Code only groups, not a description that names Claude Code', () => {
  const gemini: PricingModel = {
    ...opus,
    id: 10,
    model_name: 'gemini-4-neon',
    enable_groups: ['Gemini-Ultra'],
  }
  render(
    <PriceBoard
      models={[opus, gemini]}
      groupRatio={{ [GROUP]: 1.9, 'Gemini-Ultra': 1.3 }}
      usableGroup={{
        [GROUP]: '上游渠道满血号池',
        'Gemini-Ultra': '推荐在 Claude Code 中使用',
      }}
      claudeCodeOnlyGroups={[GROUP]}
      priceRate={1}
      usdExchangeRate={6.8}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  const [claude, gemini4] = screen.getAllByRole('radio')
  expect(within(claude).getByText('Claude Code')).toBeVisible()
  expect(within(gemini4).queryByText('Claude Code')).toBeNull()
})

it('shows a marked-up model at its official price and explains its saving', async () => {
  const fable: PricingModel = {
    ...opus,
    id: 3,
    model_name: 'claude-fable-5-1',
    model_ratio: 7.5,
    cache_ratio: 0.025,
    official_price_markup: 1.5,
  }
  render(
    <PriceBoard
      models={[opus, fable]}
      groupRatio={{ [GROUP]: 1.5 }}
      usableGroup={{ [GROUP]: '' }}
      priceRate={1}
      usdExchangeRate={6.8}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  const row = within(screen.getByRole('table')).getByRole('row', {
    name: /claude-fable-5-1/,
  })
  expect(within(row).getByText('¥22.5')).toBeVisible()
  expect(within(row).getByText('Official ¥68')).toBeVisible()
  const saving = within(row).getByRole('button', { name: /Save 67%/ })
  expect(within(desktopRow()).getByText('Save 78%')).toBeVisible()

  const user = userEvent.setup()
  await user.hover(saving)
  expect(await screen.findByText(MARKUP_HELP)).toBeInTheDocument()
  await user.unhover(saving)
  await waitFor(() => expect(screen.queryByText(MARKUP_HELP)).toBeNull())

  // A click, and a tap on a touch screen, opens it too, and it stays open
  // after the pointer leaves until the reader dismisses it.
  await user.click(saving)
  expect(await screen.findByText(MARKUP_HELP)).toBeInTheDocument()
  await user.unhover(saving)
  await new Promise((resolve) => setTimeout(resolve, 400))
  expect(screen.getByText(MARKUP_HELP)).toBeInTheDocument()
  await user.keyboard('{Escape}')
  await waitFor(() => expect(screen.queryByText(MARKUP_HELP)).toBeNull())
})

it('counts the markup every model in a group carries in the group figure', () => {
  // 「DeepSeek（官Key）」 at 0.6x: each model's base price is DeepSeek's CNY
  // list price, so its markup is the exchange rate, 6.8, and ¥1 per $1 is
  // 6 of the official price, not 0.9.
  const deepseek = 'DeepSeek（官Key）'
  const marked = (name: string, markup: number): PricingModel => ({
    id: 0,
    model_name: name,
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 4,
    cache_ratio: 0.02,
    enable_groups: [deepseek],
    official_price_markup: markup,
  })
  render(
    <PriceBoard
      models={[
        opus,
        marked('deepseek-v4.1-flash', 6.8),
        { ...marked('deepseek-v4-pro', 6.8), model_ratio: 4.5 },
      ]}
      groupRatio={{ [GROUP]: 1.5, [deepseek]: 0.6 }}
      usableGroup={{ [GROUP]: '', [deepseek]: '' }}
      priceRate={1}
      usdExchangeRate={6.8}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  const card = screen.getByRole('radio', { name: new RegExp(deepseek) })
  expect(within(card).getByText('6 of official price')).toBeVisible()
  expect(within(card).queryByText('0.9 of official price')).toBeNull()
  // A Claude group with an unmarked model keeps its plain figure.
  const claude = screen.getByRole('radio', { name: new RegExp(GROUP) })
  expect(within(claude).getByText('2.2 of official price')).toBeVisible()
})

it('shows a GLM group at the saving of its unmarked models because flashx and prime carry no markup', () => {
  // 「GLM（官Key）」 at 0.7x: glm-5.3 and glm-5.3-flash are CNY-listed, so at
  // markup 6.8 they cost 70% of the official price, while glm-5.3-flashx and
  // glm-5.3-prime sell at the dollar-equivalent official price and carry no
  // markup. The group's floor is therefore 1 and its figure is the plain 0.7
  // in dollar terms: ¥1 buys $1, which is about 1 of the official price.
  const glm = 'GLM（官Key）'
  const glmModel = (name: string, markup?: number): PricingModel => ({
    id: 0,
    model_name: name,
    quota_type: 0,
    model_ratio: 1,
    completion_ratio: 4,
    cache_ratio: 0.02,
    enable_groups: [glm],
    official_price_markup: markup,
  })
  render(
    <PriceBoard
      models={[
        opus,
        glmModel('glm-5.3', 6.8),
        glmModel('glm-5.3-flash', 6.8),
        glmModel('glm-5.3-flashx'),
        glmModel('glm-5.3-prime'),
      ]}
      groupRatio={{ [GROUP]: 1.5, [glm]: 0.7 }}
      usableGroup={{ [GROUP]: '', [glm]: '' }}
      priceRate={1}
      usdExchangeRate={6.8}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  const card = screen.getByRole('radio', { name: new RegExp(glm) })
  expect(within(card).getByText('1 of official price')).toBeVisible()
  expect(within(card).queryByText('7 of official price')).toBeNull()
})

const MARKUP_HELP =
  'This model costs more to serve, so it is priced at 1.5× the official price before the group discount.'

const imageModel: PricingModel = {
  id: 3,
  model_name: 'gpt-image-2',
  quota_type: 1,
  model_ratio: 0,
  model_price: 0.075,
  completion_ratio: 0,
  enable_groups: ['GPT'],
}

it('lists a per-request model apart, at its price per request in the group', () => {
  const chat: PricingModel = {
    ...opus,
    model_name: 'gpt-6-sol',
    enable_groups: ['GPT'],
  }
  render(
    <PriceBoard
      models={[chat, imageModel]}
      groupRatio={{ GPT: 0.8 }}
      usableGroup={{ GPT: '' }}
      priceRate={1}
      usdExchangeRate={6.8}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  const perRequest = screen.getByRole('table', { name: 'Per-request' })
  const row = within(perRequest).getByRole('row', { name: /gpt-image-2/ })
  // 0.075 × 0.8 × ¥1, with no official price beside it.
  expect(within(row).getByText('¥0.06')).toBeVisible()
  expect(within(row).queryByText(/Official/)).toBeNull()
  expect(within(perRequest).queryByText('gpt-6-sol')).toBeNull()

  const [tokenTable] = screen.getAllByRole('table')
  expect(tokenTable).not.toBe(perRequest)
  expect(within(tokenTable).getByText('gpt-6-sol')).toBeInTheDocument()
  expect(within(tokenTable).queryByText('gpt-image-2')).toBeNull()
})

it('shows only the per-request table for a group of per-request models', () => {
  render(
    <PriceBoard
      models={[
        {
          ...imageModel,
          model_name: 'grok-imagine-image',
          model_price: 0.05,
          enable_groups: ['Grok'],
        },
      ]}
      groupRatio={{ Grok: 1.2 }}
      usableGroup={{ Grok: '' }}
      priceRate={1}
      usdExchangeRate={6.8}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  expect(screen.getAllByRole('table')).toHaveLength(1)
  const row = within(
    screen.getByRole('table', { name: 'Per-request' })
  ).getByRole('row', { name: /grok-imagine-image/ })
  expect(within(row).getByText('¥0.06')).toBeVisible()
  expect(screen.queryByText('Input price')).toBeNull()
})

it('shows the same prices in USD and HKD, keeping the saving, and offers the picked currencies', async () => {
  const onCurrencyChange = vi.fn()
  const rates = { usdExchangeRate: 6.8, hkdPerCny: 1.089 }
  const board = (currency: 'usd' | 'hkd') => (
    <PriceBoard
      models={[opus]}
      groupRatio={{ [GROUP]: 1.5 }}
      usableGroup={{ [GROUP]: '' }}
      priceRate={1}
      usdExchangeRate={6.8}
      money={priceMoney(currency, rates)}
      currencies={availablePriceCurrencies(rates)}
      onCurrencyChange={onCurrencyChange}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )
  const { rerender } = render(board('usd'))

  // ¥6 paid and ¥27.2 official, at $1 = ¥6.8: the official price is the USD list price.
  expect(within(desktopRow()).getByText('$0.8824')).toBeVisible()
  expect(within(desktopRow()).getByText('Official $4')).toBeVisible()
  expect(within(desktopRow()).getByText('Save 78%')).toBeVisible()

  rerender(board('hkd'))
  expect(within(desktopRow()).getByText('HK$6.534')).toBeVisible()
  expect(within(desktopRow()).getByText('Official HK$29.6208')).toBeVisible()
  expect(within(desktopRow()).getByText('Save 78%')).toBeVisible()

  await userEvent
    .setup()
    .click(screen.getByRole('combobox', { name: 'Currency' }))
  await userEvent
    .setup()
    .click(await screen.findByRole('option', { name: 'CNY ¥' }))
  expect(onCurrencyChange).toHaveBeenCalledWith('cny')
})

it('prices a ruble site in rubles and names its recharge rate in rubles', () => {
  const rates = { usdExchangeRate: 82, configured: ['rub', 'usd'] as const }
  render(
    <PriceBoard
      models={[opus]}
      groupRatio={{ [GROUP]: 1.5 }}
      usableGroup={{ [GROUP]: '' }}
      priceRate={20}
      usdExchangeRate={82}
      money={priceMoney('rub', { ...rates, configured: [...rates.configured] })}
      {...boardControls()}
      onModelClick={vi.fn()}
    />
  )

  const row = desktopRow()
  expect(within(row).getByText('₽120')).toBeVisible()
  expect(within(row).getByText('Official ₽328')).toBeVisible()
  expect(screen.getByText('₽20 recharged buys $1 of credit')).toBeVisible()
  expect(screen.queryByText(/¥/)).not.toBeInTheDocument()
  expect(screen.getByText(/Usage is charged in rubles/)).toBeVisible()
  expect(screen.queryByText(/charged in USD/)).not.toBeInTheDocument()
})

it('keeps the yuan recharge line on CoreCode', () => {
  renderBoard(1, 6.8)

  expect(screen.getByText('¥1 recharged buys $1 of credit')).toBeVisible()
  expect(screen.getByText(/Usage is charged in USD/)).toBeVisible()
})
