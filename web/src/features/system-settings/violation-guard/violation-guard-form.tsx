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
import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'

import {
  SettingsForm,
  SettingsFormGrid,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { useUpdateOption } from '../hooks/use-update-option'

// Mirrors ValidateViolationGuardOption on the server.
const violationGuardSchema = z.object({
  enabled: z.boolean(),
  mode: z.enum(['observe', 'enforce']),
  suspend_hours: z.number().int().min(0),
  suspend_strikes: z.number().int().min(0),
  ban_strikes: z.number().int().min(0),
  strike_window_days: z.number().int().min(1),
  lenient_categories: z.string(),
  lenient_warnings: z.number().int().min(0),
  client_check_limit: z.number().int().min(0),
  uncounted_models: z.string(),
  model_refusal_limit: z.number().int().min(0),
})

type ViolationGuardFormValues = z.output<typeof violationGuardSchema>

export type ViolationGuardValues = {
  'violation_guard_setting.enabled': boolean
  'violation_guard_setting.mode': 'observe' | 'enforce'
  'violation_guard_setting.suspend_hours': number
  'violation_guard_setting.suspend_strikes': number
  'violation_guard_setting.ban_strikes': number
  'violation_guard_setting.strike_window_days': number
  'violation_guard_setting.lenient_categories': string
  'violation_guard_setting.lenient_warnings': number
  'violation_guard_setting.client_check_limit': number
  'violation_guard_setting.uncounted_models': string
  'violation_guard_setting.model_refusal_limit': number
}

type ViolationGuardFormProps = {
  defaultValues: ViolationGuardValues
}

const toFormValues = (
  defaults: ViolationGuardValues
): ViolationGuardFormValues => ({
  enabled: defaults['violation_guard_setting.enabled'],
  mode: defaults['violation_guard_setting.mode'],
  suspend_hours: defaults['violation_guard_setting.suspend_hours'],
  suspend_strikes: defaults['violation_guard_setting.suspend_strikes'],
  ban_strikes: defaults['violation_guard_setting.ban_strikes'],
  strike_window_days: defaults['violation_guard_setting.strike_window_days'],
  lenient_categories: defaults['violation_guard_setting.lenient_categories'],
  lenient_warnings: defaults['violation_guard_setting.lenient_warnings'],
  client_check_limit: defaults['violation_guard_setting.client_check_limit'],
  uncounted_models: defaults['violation_guard_setting.uncounted_models'],
  model_refusal_limit: defaults['violation_guard_setting.model_refusal_limit'],
})

const toOptionValues = (
  values: ViolationGuardFormValues
): ViolationGuardValues => ({
  'violation_guard_setting.enabled': values.enabled,
  'violation_guard_setting.mode': values.mode,
  'violation_guard_setting.suspend_hours': values.suspend_hours,
  'violation_guard_setting.suspend_strikes': values.suspend_strikes,
  'violation_guard_setting.ban_strikes': values.ban_strikes,
  'violation_guard_setting.strike_window_days': values.strike_window_days,
  'violation_guard_setting.lenient_categories':
    values.lenient_categories.trim(),
  'violation_guard_setting.lenient_warnings': values.lenient_warnings,
  'violation_guard_setting.client_check_limit': values.client_check_limit,
  'violation_guard_setting.uncounted_models': values.uncounted_models.trim(),
  'violation_guard_setting.model_refusal_limit': values.model_refusal_limit,
})

export function ViolationGuardForm(props: ViolationGuardFormProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const form = useForm<
    ViolationGuardFormValues,
    unknown,
    ViolationGuardFormValues
  >({
    resolver: zodResolver(violationGuardSchema),
    mode: 'onChange',
    defaultValues: toFormValues(props.defaultValues),
  })

  useEffect(() => {
    form.reset(toFormValues(props.defaultValues))
  }, [props.defaultValues, form])

  const onSubmit = async (values: ViolationGuardFormValues) => {
    const normalized = toOptionValues(values)
    for (const key of Object.keys(normalized) as Array<
      keyof ViolationGuardValues
    >) {
      const value = normalized[key]
      if (value !== props.defaultValues[key]) {
        await updateOption.mutateAsync({ key, value })
      }
    }
  }

  const numberField = (
    name:
      | 'suspend_hours'
      | 'suspend_strikes'
      | 'ban_strikes'
      | 'strike_window_days'
      | 'lenient_warnings'
      | 'client_check_limit'
      | 'model_refusal_limit',
    label: string,
    description: string,
    min: number
  ) => (
    <FormField
      control={form.control}
      name={name}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{label}</FormLabel>
          <FormControl>
            <Input
              type='number'
              min={min}
              step={1}
              {...field}
              onChange={(e) =>
                field.onChange(Number.parseInt(e.target.value, 10) || min)
              }
            />
          </FormControl>
          <FormDescription>{description}</FormDescription>
          <FormMessage />
        </FormItem>
      )}
    />
  )

  return (
    <Form {...form}>
      <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
        <SettingsPageFormActions
          onSave={form.handleSubmit(onSubmit)}
          isSaving={updateOption.isPending}
          saveLabel='Save violation settings'
        />
        <FormField
          control={form.control}
          name='enabled'
          render={({ field }) => (
            <SettingsSwitchItem>
              <SettingsSwitchContent>
                <FormLabel>{t('Enable violation handling')}</FormLabel>
                <FormDescription>
                  {t(
                    'When the upstream model refuses a request under its usage policy, record a violation against the customer who sent it. Requests from administrators and root skip risk control and are not recorded.'
                  )}
                </FormDescription>
              </SettingsSwitchContent>
              <FormControl>
                <Switch
                  checked={field.value}
                  onCheckedChange={field.onChange}
                />
              </FormControl>
            </SettingsSwitchItem>
          )}
        />
        <SettingsFormGrid>
          <FormField
            control={form.control}
            name='mode'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Mode')}</FormLabel>
                <Select
                  items={[
                    { value: 'observe', label: t('Observe - record only') },
                    {
                      value: 'enforce',
                      label: t('Enforce - suspend and disable'),
                    },
                  ]}
                  value={field.value}
                  onValueChange={field.onChange}
                >
                  <FormControl>
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      <SelectItem value='observe'>
                        {t('Observe - record only')}
                      </SelectItem>
                      <SelectItem value='enforce'>
                        {t('Enforce - suspend and disable')}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {t(
                    'Observe mode records what would have happened and restricts no one.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          {numberField(
            'suspend_hours',
            t('Suspension hours'),
            t(
              'How long a suspension lasts. 0 means no suspension; violations are still counted.'
            ),
            0
          )}
          {numberField(
            'suspend_strikes',
            t('Violations before suspending'),
            t(
              'Suspend the customer API access at this many violations within the counting window; an earlier violation only blocks its conversation. 0 and 1 suspend at the first violation.'
            ),
            0
          )}
          {numberField(
            'ban_strikes',
            t('Violations before disabling'),
            t(
              'Disable the account when this many violations fall within the counting window. 0 never disables the account.'
            ),
            0
          )}
          {numberField(
            'strike_window_days',
            t('Counting window (days)'),
            t(
              'Violations older than this no longer count toward disabling, and a refused conversation stays blocked for this long.'
            ),
            1
          )}
          <FormField
            control={form.control}
            name='lenient_categories'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Warn-first categories')}</FormLabel>
                <FormControl>
                  <Input placeholder='reasoning_extraction' {...field} />
                </FormControl>
                <FormDescription>
                  {t(
                    'Refusal categories, separated by commas, whose refusals are first only warnings: the customer is not suspended and a warning does not count toward disabling. The customer can continue the refused conversation; it is blocked only when the upstream refuses it again within ten minutes. A refusal the upstream gives no category for is treated the same while this list is not empty.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          {numberField(
            'lenient_warnings',
            t('Warnings per category per day'),
            t(
              'How many refusals of one warn-first category within 24 hours are only warnings; the next one counts as a violation. Refusals within ten minutes of each other count once. 0 counts the first refusal.'
            ),
            0
          )}
          {numberField(
            'client_check_limit',
            t('Client check limit'),
            t(
              'Stop forwarding the client checks of a customer, such as the check Claude Code auto mode sends before a tool call, once the upstream has refused this many of them within 24 hours. They never count as violations. 0 always forwards them.'
            ),
            0
          )}
          <FormField
            control={form.control}
            name='uncounted_models'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Uncounted models')}</FormLabel>
                <FormControl>
                  <Input placeholder='claude-fable' {...field} />
                </FormControl>
                <FormDescription>
                  {t(
                    "Model name prefixes, separated by commas, whose upstream classifier often refuses a client's own system prompt or tools. Their refusals of a warn-first category are recorded but never count as violations or use a warning; the refused conversation is still held."
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          {numberField(
            'model_refusal_limit',
            t('Uncounted model refusal limit'),
            t(
              "Stop forwarding a customer's requests to the uncounted models once the upstream has refused this many of them within 24 hours, and tell the customer to use another model. 0 always forwards them."
            ),
            0
          )}
        </SettingsFormGrid>
      </SettingsForm>
    </Form>
  )
}
