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
import { useQuery } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { handleServerError } from '@/lib/handle-server-error'
import { useAuthStore } from '@/stores/auth-store'

import {
  getCrmPrompt,
  isCrmPromptDone,
  markCrmPromptShown,
  storeCrmPromptDone,
  submitCrmWechat,
} from '../api'
import { onCrmPromptCheck } from '../check'

// The same rule the server applies: a WeChat ID, a phone number or a QQ email.
const WECHAT_ID_PATTERN = /^[A-Za-z0-9_\-+.@]{2,64}$/

// Shows a possible key account the account manager's WeChat QR code, once.
// The server decides who is a lead (a large top-up, an invoice application);
// showing the prompt ends it, whether the customer answers or closes it.
export function CrmPrompt() {
  const { t } = useTranslation()
  const userId = useAuthStore((s) => s.auth.user?.id ?? 0)
  const [done, setDone] = useState(() => userId > 0 && isCrmPromptDone(userId))
  const [open, setOpen] = useState(false)
  const [wechatId, setWechatId] = useState('')
  const [invalid, setInvalid] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const shown = useRef(false)

  const query = useQuery({
    queryKey: ['crm-prompt'],
    queryFn: getCrmPrompt,
    enabled: userId > 0 && !done,
    retry: false,
    staleTime: 5 * 60 * 1000,
    meta: { errorToast: false },
  })

  // refetch runs a disabled query too, so it checks done itself.
  const { refetch } = query
  useEffect(
    () =>
      onCrmPromptCheck(() => {
        if (!done && !shown.current) void refetch()
      }),
    [done, refetch]
  )

  useEffect(() => {
    const state = query.data
    if (!state || shown.current) return
    if (state.done) {
      storeCrmPromptDone(userId)
      setDone(true)
      return
    }
    if (!state.pending) return
    shown.current = true
    setOpen(true)
    storeCrmPromptDone(userId)
    void markCrmPromptShown().catch(() => {
      // The prompt was shown; a lost report only means the server may ask
      // once more on another browser.
    })
  }, [query.data, userId])

  async function handleSubmit(event: React.FormEvent) {
    event.preventDefault()
    const value = wechatId.trim()
    if (!WECHAT_ID_PATTERN.test(value)) {
      setInvalid(true)
      return
    }
    setSubmitting(true)
    try {
      await submitCrmWechat(value)
      toast.success(t('Thanks! Your account manager will add you soon.'))
      setOpen(false)
    } catch (error: unknown) {
      handleServerError(error, t('Failed to save your WeChat ID'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={setOpen}
      contentClassName='sm:max-w-sm'
      title={t('Add your dedicated account manager for more discount offers!')}
      bodyClassName='flex flex-col items-center gap-4'
    >
      <img
        src='/account-manager-qr.jpg'
        alt={t('Account manager WeChat QR code')}
        width={240}
        height={305}
        className='h-auto w-60 rounded-md'
      />
      <form
        onSubmit={handleSubmit}
        className='flex w-full flex-col gap-2'
        noValidate
      >
        <Label htmlFor='crm-wechat-id' className='text-muted-foreground'>
          {t(
            'You are also welcome to leave your WeChat ID so we can serve you better.'
          )}
        </Label>
        <Input
          id='crm-wechat-id'
          value={wechatId}
          autoComplete='off'
          maxLength={64}
          placeholder={t('WeChat ID')}
          aria-invalid={invalid}
          onChange={(event) => {
            setWechatId(event.target.value)
            setInvalid(false)
          }}
        />
        {invalid && (
          <p className='text-destructive text-sm'>
            {t('Enter a valid WeChat ID')}
          </p>
        )}
        <Button type='submit' disabled={submitting || !wechatId.trim()}>
          {submitting && <Loader2 className='animate-spin' />}
          {t('Confirm')}
        </Button>
      </form>
    </Dialog>
  )
}
