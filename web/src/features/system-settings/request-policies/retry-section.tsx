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
import { useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import { SettingsCard } from '../components/settings-card'
import { SettingsSwitchField } from '../components/settings-form-layout'
import { safeNumberFieldProps } from '../utils/numeric-field'
import type { RoutingPolicyFormValues } from './routing-form'

export function RetrySection({
  supportsAttemptLimit,
  supportsFirstByteTimeout,
  supportsAvoidFailing,
}: {
  supportsAttemptLimit: boolean
  supportsFirstByteTimeout: boolean
  supportsAvoidFailing: boolean
}) {
  const { t } = useTranslation()
  const form = useFormContext<RoutingPolicyFormValues>()
  return (
    <SettingsCard title={t('Retry budget')} className='shadow-none'>
      <div className='space-y-4'>
        <FormField
          control={form.control}
          name='RetryTimes'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Maximum retries')}</FormLabel>
              <FormControl>
                <Input
                  type='number'
                  min={0}
                  max={99}
                  step={1}
                  {...safeNumberFieldProps(field)}
                />
              </FormControl>
              <FormDescription>
                {t('Excludes the first attempt. Counted per group.')}
              </FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
        {supportsAttemptLimit && (
          <FormField
            control={form.control}
            name='RelayMaxAttempts'
            render={({ field }) => (
              <FormItem>
                <FormLabel>
                  {t('Maximum channel attempts per request')}
                </FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={0}
                    step={1}
                    {...safeNumberFieldProps(field)}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Includes the first attempt across all groups. 0 disables this limit.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        )}
        {supportsFirstByteTimeout && (
          <FormField
            control={form.control}
            name='RelayStreamFirstByteTimeoutSeconds'
            render={({ field }) => (
              <FormItem>
                <FormLabel>
                  {t('Streaming first byte timeout (seconds)')}
                </FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    min={0}
                    max={1800}
                    step={1}
                    {...safeNumberFieldProps(field)}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'If the upstream has sent nothing by then and another channel is available, the request moves to it. The abandoned attempt may still be billed upstream. 0 disables this limit.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        )}
        {supportsAvoidFailing && (
          <FormField
            control={form.control}
            name='RelayAvoidFailingChannels'
            render={({ field }) => (
              <SettingsSwitchField
                controlId='RelayAvoidFailingChannels'
                checked={field.value}
                onCheckedChange={field.onChange}
                label={t('Step around failing channels')}
                description={t(
                  'When a channel fails a model at least 5 times within a minute, and in at least 80% of attempts, requests go to the other channels of the group first. After a minute one request tests it: an answer restores the channel, a failure doubles the wait up to 5 minutes. With no other channel it is used as usual.'
                )}
              />
            )}
          />
        )}
        <FormField
          control={form.control}
          name='AutomaticRetryStatusCodes'
          render={({ field }) => (
            <FormItem>
              <FormLabel>{t('Auto-retry status codes')}</FormLabel>
              <FormControl>
                <Input
                  {...field}
                  placeholder={t('e.g. 401, 403, 429, 500-599')}
                />
              </FormControl>
              <FormDescription>{t('2xx is always excluded.')}</FormDescription>
              <FormMessage />
            </FormItem>
          )}
        />
      </div>
    </SettingsCard>
  )
}
