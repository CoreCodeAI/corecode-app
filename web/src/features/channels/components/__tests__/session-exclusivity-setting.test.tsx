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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useForm } from 'react-hook-form'
import { describe, expect, test } from 'vitest'

import { Form } from '@/components/ui/form'

import {
  CHANNEL_FORM_DEFAULT_VALUES,
  buildSettingJSON,
  channelFormSchema,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
  transformFormDataToUpdatePayload,
  type ChannelFormValues,
} from '../../lib/channel-form'
import { channelSchema } from '../../types'
import { SessionExclusivitySetting } from '../session-exclusivity-setting'

function SettingsForm(props: {
  disabled?: boolean
  enabled?: boolean
  onSave: (value: string) => void
}) {
  const form = useForm<ChannelFormValues>({
    defaultValues: {
      ...CHANNEL_FORM_DEFAULT_VALUES,
      session_exclusive: props.enabled,
    },
  })
  return (
    <Form {...form}>
      <form
        onSubmit={form.handleSubmit((values) =>
          props.onSave(buildSettingJSON(values))
        )}
      >
        <SessionExclusivitySetting disabled={props.disabled} />
        <button type='submit'>Save</button>
      </form>
    </Form>
  )
}

describe('Session Exclusivity channel setting', () => {
  test.each([undefined, false, true])(
    'preserves setting %s through create, update and reload',
    (enabled) => {
      const channel = channelSchema.parse({
        id: 1,
        name: 'Test channel',
        key: '',
        type: 1,
        status: 1,
        created_time: 0,
        test_time: 0,
        response_time: 0,
        balance_updated_time: 0,
        setting: JSON.stringify({ session_exclusive: enabled }),
      })
      const values = transformChannelToFormDefaults(channel)
      const payloads = [
        transformFormDataToCreatePayload(values).channel,
        transformFormDataToUpdatePayload(values, channel.id),
      ]
      for (const payload of payloads) {
        expect(JSON.parse(payload.setting as string).session_exclusive).toBe(
          enabled === true
        )
        expect(
          transformChannelToFormDefaults({
            ...channel,
            setting: payload.setting,
          }).session_exclusive
        ).toBe(enabled === true)
      }
    }
  )

  test('new channels default to Session Exclusivity disabled', () => {
    expect(
      JSON.parse(buildSettingJSON(CHANNEL_FORM_DEFAULT_VALUES))
        .session_exclusive
    ).toBe(false)
  })

  test('schema accepts on and off and rejects non-boolean values', () => {
    expect(
      channelFormSchema.parse({
        ...CHANNEL_FORM_DEFAULT_VALUES,
        name: 'Test channel',
        type: 1,
        base_url: 'https://api.example.com',
        key: 'sk-test',
        models: 'gpt-4o',
        session_exclusive: true,
      }).session_exclusive
    ).toBe(true)
    expect(
      channelFormSchema.safeParse({
        ...CHANNEL_FORM_DEFAULT_VALUES,
        name: 'Test channel',
        type: 1,
        base_url: 'https://api.example.com',
        key: 'sk-test',
        models: 'gpt-4o',
        session_exclusive: 'yes',
      }).success
    ).toBe(false)
  })

  test('exposes an accessible switch and saves on and off', async () => {
    const user = userEvent.setup()
    const saved: string[] = []
    render(<SettingsForm onSave={(value) => saved.push(value)} />)
    const toggle = screen.getByRole('switch', { name: 'Session Exclusivity' })
    expect(toggle).not.toBeChecked()
    await user.click(toggle)
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(JSON.parse(saved[0]).session_exclusive).toBe(true)
    toggle.focus()
    await user.keyboard(' ')
    await user.click(screen.getByRole('button', { name: 'Save' }))
    expect(JSON.parse(saved[1]).session_exclusive).toBe(false)
  })

  test('locked channel settings prevent toggling', async () => {
    const user = userEvent.setup()
    render(<SettingsForm disabled enabled onSave={() => undefined} />)
    const toggle = screen.getByRole('switch', { name: 'Session Exclusivity' })
    expect(toggle).toHaveAttribute('aria-disabled', 'true')
    await user.click(toggle)
    expect(toggle).toBeChecked()
  })
})
