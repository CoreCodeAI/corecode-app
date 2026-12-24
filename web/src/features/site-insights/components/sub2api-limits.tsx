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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'

import { useInsightsFormat } from '../lib'
import {
  accountsPastLimit,
  defaultLimit,
  LIMIT_WINDOWS,
  parseLimitRange,
  saveSub2APILimits,
  SUB2API_LIMITS_KEY,
  useLimitText,
  type EffectiveLimit,
  type LimitRange,
  type LimitTarget,
  type LimitWindow,
  type Sub2APILimits,
  type WindowLimits,
} from '../sub2api-limits'
import type { Sub2APIQuotaAccount } from '../sub2api-quota'

/** Where one window stops the account, under its reading; selecting it edits. */
export function LimitLine(props: {
  limit: EffectiveLimit
  onEdit: () => void
}) {
  const { t } = useTranslation()
  const limitText = useLimitText()
  const { limit } = props
  let text = limitText(limit)
  if (limit.percent !== null && limit.min !== limit.max) {
    text = `${limitText({ min: limit.percent, max: limit.percent })} (${text})`
  }
  return (
    <Button
      variant='link'
      size='sm'
      className='text-muted-foreground h-auto max-w-full justify-start p-0 text-left text-xs whitespace-normal tabular-nums underline decoration-dotted underline-offset-2 sm:whitespace-nowrap'
      onClick={props.onEdit}
    >
      {limit.min >= 100 ? text : t('Stops at {{limit}}', { limit: text })}
      {limit.source.startsWith('account') ? ` · ${t('Own')}` : null}
    </Button>
  )
}

type Draft = { on: boolean; min: string; max: string }

function WindowLimitFields(props: {
  window: LimitWindow
  draft: Draft
  onChange: (draft: Draft) => void
  /** The limit in force while this one is off. */
  followed: LimitRange
  own: boolean
  /** Whether saving changes this limit. */
  changed: boolean
  /** Accounts taking traffic that this limit governs. */
  governed: Sub2APIQuotaAccount[]
  now: number
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const limitText = useLimitText()
  const id = useId()
  const { draft } = props
  const range = parseLimitRange(draft.min, draft.max)
  const invalid = draft.on && range === null
  const limit = draft.on ? range : props.followed
  const past =
    props.changed && limit
      ? accountsPastLimit(props.governed, props.window, limit, props.now).length
      : 0
  const title = props.window === '5h' ? t('5-hour window') : t('7-day window')
  let followedText = t('Follows Sub2API’s single percentage: {{limit}}.', {
    limit: limitText(props.followed),
  })
  if (props.own) {
    followedText = t('Follows the default: {{limit}}.', {
      limit: limitText(props.followed),
    })
  }
  return (
    <fieldset className='grid gap-2 rounded-lg border p-3'>
      <legend className='sr-only'>{title}</legend>
      <div className='flex items-center justify-between gap-3'>
        <Label htmlFor={`${id}-on`}>{title}</Label>
        <Switch
          id={`${id}-on`}
          checked={draft.on}
          onCheckedChange={(on) => props.onChange({ ...draft, on })}
        />
      </div>
      {draft.on ? (
        <div className='grid grid-cols-2 gap-3'>
          {(['min', 'max'] as const).map((bound) => (
            <div key={bound} className='grid gap-1'>
              <Label
                htmlFor={`${id}-${bound}`}
                className='text-muted-foreground text-xs'
              >
                {bound === 'min' ? t('From (%)') : t('To (%)')}
              </Label>
              <Input
                id={`${id}-${bound}`}
                inputMode='numeric'
                autoComplete='off'
                value={draft[bound]}
                aria-invalid={invalid}
                aria-describedby={invalid ? `${id}-error` : undefined}
                onChange={(event) =>
                  props.onChange({ ...draft, [bound]: event.target.value })
                }
              />
            </div>
          ))}
        </div>
      ) : (
        <p className='text-muted-foreground text-xs'>{followedText}</p>
      )}
      {invalid ? (
        <p id={`${id}-error`} className='text-destructive text-xs'>
          {t(
            'Enter whole numbers from 1 to 100, the first no larger than the second.'
          )}
        </p>
      ) : null}
      {past > 0 && limit ? (
        <p className='text-xs text-amber-600 dark:text-amber-400' role='status'>
          {t(
            '{{count}} of {{total}} accounts taking traffic have already used {{percent}} or more. Saving can stop them until the window resets.',
            {
              count: past,
              total: props.governed.length,
              percent: fmt.pct(limit.min / 100),
            }
          )}
        </p>
      ) : null}
    </fieldset>
  )
}

/**
 * Sets the 5-hour and 7-day limits of a platform's accounts or of one account.
 * Mount it when it opens: it starts from the limits as they are then.
 */
export function LimitsDialog(props: {
  target: LimitTarget
  title: string
  limits: Sub2APILimits
  accounts: Sub2APIQuotaAccount[]
  now: number
  onClose: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const formId = useId()
  const { target, limits } = props
  const own = 'account' in target
  const name = own ? target.account.platform : target.platform
  const platform = limits.platforms.find((item) => item.platform === name)
  const byId = new Map(limits.accounts.map((item) => [item.id, item]))
  const current = own ? byId.get(target.account.id) : platform

  const followed = (window: LimitWindow): LimitRange => {
    if (!own) {
      const percent = platform?.fallback_percent ?? 100
      return { min: percent, max: percent }
    }
    // Sub2API's single percentage on the account comes before the default.
    const effective = byId.get(target.account.id)?.effective[window]
    return effective?.source === 'account_fixed'
      ? effective
      : defaultLimit(platform, window)
  }
  const governed = (window: LimitWindow) => {
    if (own) return target.account.available ? [target.account] : []
    return props.accounts.filter(
      (account) =>
        account.platform === name &&
        account.available &&
        byId
          .get(account.id)
          ?.effective[window]?.source.startsWith('platform') === true
    )
  }
  const initial = (window: LimitWindow): Draft => {
    const set = current?.limits[window] ?? null
    const range = set ?? followed(window)
    return { on: set !== null, min: `${range.min}`, max: `${range.max}` }
  }
  const [drafts, setDrafts] = useState<Record<LimitWindow, Draft>>(() => ({
    '5h': initial('5h'),
    '7d': initial('7d'),
  }))
  const change = (window: LimitWindow): LimitRange | null =>
    drafts[window].on
      ? parseLimitRange(drafts[window].min, drafts[window].max)
      : null
  const next: WindowLimits = { '5h': change('5h'), '7d': change('7d') }
  const valid = LIMIT_WINDOWS.every(
    (window) => !drafts[window].on || next[window] !== null
  )
  const differs = (window: LimitWindow) => {
    const before = current?.limits[window] ?? null
    const after = next[window]
    return before?.min !== after?.min || before?.max !== after?.max
  }
  const changed = LIMIT_WINDOWS.some(differs)

  const save = useMutation({
    mutationFn: () => saveSub2APILimits(target, next),
    onSuccess: (saved) => {
      client.setQueryData(SUB2API_LIMITS_KEY, saved)
      toast.success(t('Saved successfully'))
      props.onClose()
    },
    onError: (error: Error) => {
      toast.error(error.message)
      // The answer may be lost after the save: read what is in force.
      void client.invalidateQueries({ queryKey: SUB2API_LIMITS_KEY })
    },
  })

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) props.onClose()
      }}
      title={props.title}
      description={t(
        'An account that has used this share of a window takes no traffic until the window resets. From a range, every account draws a new whole percentage for each window.'
      )}
      contentClassName='sm:max-w-md'
      footer={
        <>
          <Button variant='outline' onClick={props.onClose}>
            {t('Cancel')}
          </Button>
          <Button
            type='submit'
            form={formId}
            disabled={save.isPending || !valid || !changed}
          >
            {t('Save')}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        className='grid gap-3'
        onSubmit={(event) => {
          event.preventDefault()
          if (valid && changed && !save.isPending) save.mutate()
        }}
      >
        {LIMIT_WINDOWS.map((window) => (
          <WindowLimitFields
            key={window}
            window={window}
            draft={drafts[window]}
            onChange={(draft) =>
              setDrafts((all) => ({ ...all, [window]: draft }))
            }
            followed={followed(window)}
            own={own}
            changed={differs(window)}
            governed={governed(window)}
            now={props.now}
          />
        ))}
        <p className='text-muted-foreground text-xs'>
          {t('Equal numbers fix the limit. 100 sets no limit.')}
        </p>
      </form>
    </Dialog>
  )
}
