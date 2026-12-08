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
import { describe, expect, it } from 'vitest'

import { groupVendorKey, sortGroupsByVendor, vendorCounts } from '../lib/vendor'

const GROUPS = [
  { name: 'Claude 满血（仅限CC）', model: 'claude-opus-5-5' },
  { name: 'Claude 满血（可外接）', model: 'claude-opus-5-5' },
  { name: 'GPT（仅限Codex）', model: 'gpt-6.1-sol' },
  { name: 'GPT', model: 'gpt-6.1-sol' },
  { name: 'Grok', model: 'grok-4.7' },
  { name: 'DeepSeek（官Key）', model: 'deepseek-flash' },
  { name: 'GLM（官Key）', model: 'glm-5.3' },
  { name: 'GPT生图1-4K', model: 'gpt-image-2.5-sunburst' },
  { name: 'Seedance视频', model: 'seedance-2.5-720p-fixed' },
  { name: 'GPT 福利', model: 'gpt-6.1-sol' },
]

describe('vendorCounts', () => {
  it('counts the live groups by vendor: Claude, GPT, Grok, DeepSeek, Zhipu, Seedance', () => {
    expect(vendorCounts(GROUPS).map((item) => [item.key, item.count])).toEqual([
      ['Anthropic', 2],
      ['OpenAI', 4],
      ['xAI', 1],
      ['DeepSeek', 1],
      ['Zhipu', 1],
      ['ByteDance', 1],
    ])
    expect(
      vendorCounts(GROUPS).find((item) => item.key === 'DeepSeek')?.icon
    ).toBe('DeepSeek.Color')
    expect(
      vendorCounts(GROUPS).find((item) => item.key === 'Zhipu')?.icon
    ).toBe('Zhipu.Color')
  })

  it('names a group with no traffic by its own name', () => {
    expect(groupVendorKey({ name: 'Claude 备用', model: null })).toBe(
      'Anthropic'
    )
  })

  it('puts groups of no known vendor last, under an empty key', () => {
    const counts = vendorCounts([
      { name: '神秘分组', model: null },
      { name: 'GPT', model: 'gpt-6.1-sol' },
    ])
    expect(counts.map((item) => item.key)).toEqual(['OpenAI', ''])
    expect(counts[1].icon).toBeNull()
  })
})

describe('sortGroupsByVendor', () => {
  it('puts the self-hosted Claude pool ahead of every other group', () => {
    const groups = [
      { name: 'GPT', model: 'gpt-6.1-sol' },
      { name: '渠道满血Claude （仅限CC）', model: 'claude-opus-5-5' },
      { name: 'Claude 满血自建号池（仅限 CC）', model: 'claude-opus-5-5' },
    ]
    expect(sortGroupsByVendor(groups).map((group) => group.name)).toEqual([
      'Claude 满血自建号池（仅限 CC）',
      '渠道满血Claude （仅限CC）',
      'GPT',
    ])
  })

  it('orders Claude, GPT, Grok, DeepSeek, Zhipu, Seedance, then unknown, keeping order within a vendor', () => {
    const shuffled = [
      { name: '神秘分组', model: null },
      { name: 'Seedance视频', model: 'seedance-2.5-720p-fixed' },
      { name: 'GLM（官Key）', model: 'glm-5.3' },
      { name: 'DeepSeek（官Key）', model: null },
      { name: 'GPT', model: 'gpt-6.1-sol' },
      { name: 'Grok', model: 'grok-4.7' },
      { name: 'Claude 满血（可外接）', model: 'claude-opus-5-5' },
      { name: 'GPT 福利', model: 'gpt-6.1-sol' },
      { name: 'Claude 满血（仅限CC）', model: 'claude-opus-5-5' },
    ]
    expect(sortGroupsByVendor(shuffled).map((group) => group.name)).toEqual([
      'Claude 满血（可外接）',
      'Claude 满血（仅限CC）',
      'GPT',
      'GPT 福利',
      'Grok',
      'DeepSeek（官Key）',
      'GLM（官Key）',
      'Seedance视频',
      '神秘分组',
    ])
  })
})
