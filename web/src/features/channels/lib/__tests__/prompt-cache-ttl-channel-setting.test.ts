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
import { describe, expect, test } from 'vitest'

import { channelSchema } from '../../types'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  channelFormSchema,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
} from '../channel-form'

const ANTHROPIC = 14

function claudeForm(values: Record<string, unknown> = {}) {
  return channelFormSchema.parse({
    ...CHANNEL_FORM_DEFAULT_VALUES,
    name: 'Claude channel',
    type: ANTHROPIC,
    base_url: 'https://api.anthropic.com',
    key: 'sk-ant-test',
    models: 'claude-opus-5-5',
    ...values,
  })
}

function settingsOf(payload: { settings?: string | null }) {
  return JSON.parse(payload.settings ?? '{}') as Record<string, unknown>
}

// The switch tells the relay the upstream really keeps a 1-hour cache
// breakpoint for an hour. It is off unless the operator turns it on, because
// an upstream that bills the 1-hour write while dropping the entry after 5
// minutes must not be sent one, and which upstreams those are is known only
// from a test.
describe('the channel setting for a real 1-hour cache', () => {
  test('defaults to off and saves what the operator chose', () => {
    expect(
      settingsOf(transformFormDataToCreatePayload(claudeForm()).channel)
    ).toMatchObject({
      prompt_cache_ttl_1h: false,
    })
    expect(
      settingsOf(
        transformFormDataToCreatePayload(
          claudeForm({ prompt_cache_ttl_1h: true })
        ).channel
      )
    ).toMatchObject({ prompt_cache_ttl_1h: true })
  })

  test('reads back a saved channel', () => {
    const channel = channelSchema.parse({
      id: 1,
      name: 'Claude channel',
      type: ANTHROPIC,
      key: 'sk-ant-test',
      status: 1,
      created_time: 1,
      test_time: 0,
      response_time: 0,
      balance_updated_time: 0,
      base_url: 'https://api.anthropic.com',
      models: 'claude-opus-5-5',
      group: 'default',
      settings: '{"prompt_cache_ttl_1h":true}',
    })

    expect(transformChannelToFormDefaults(channel).prompt_cache_ttl_1h).toBe(
      true
    )
  })

  test('is dropped on a channel that is not Anthropic', () => {
    const payload = transformFormDataToCreatePayload(
      claudeForm({
        type: 1,
        prompt_cache_ttl_1h: true,
        settings: '{"prompt_cache_ttl_1h":true}',
      })
    ).channel

    expect(settingsOf(payload)).not.toHaveProperty('prompt_cache_ttl_1h')
  })
})
