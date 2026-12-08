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
import { api } from '@/lib/api'
import { createServerError } from '@/lib/server-error-message'

type Envelope<T> = { success: boolean; message?: string; data?: T }

/** pending shows the prompt; done means it was shown and never will be again. */
export type CrmPromptState = { pending: boolean; done: boolean }

export async function getCrmPrompt(): Promise<CrmPromptState> {
  const res = await api.get<Envelope<CrmPromptState>>('/api/user/crm-prompt', {
    skipErrorHandler: true,
  })
  if (!res.data.success || !res.data.data) throw createServerError(res.data)
  return res.data.data
}

export async function markCrmPromptShown(): Promise<void> {
  await api.post('/api/user/crm-prompt/shown', {}, { skipErrorHandler: true })
}

export async function submitCrmWechat(wechatId: string): Promise<void> {
  const res = await api.post<Envelope<null>>(
    '/api/user/crm-prompt/wechat',
    { wechat_id: wechatId },
    { skipErrorHandler: true }
  )
  if (!res.data.success) throw createServerError(res.data)
}

// The browser remembers that a customer's prompt is over, so the console
// stops asking the server on every visit.
const doneKey = (userId: number) => `corecode_crm_prompt_done:${userId}`

export function isCrmPromptDone(userId: number): boolean {
  try {
    return localStorage.getItem(doneKey(userId)) === '1'
  } catch {
    return false
  }
}

export function storeCrmPromptDone(userId: number): void {
  try {
    localStorage.setItem(doneKey(userId), '1')
  } catch {
    // Without storage the server still answers done.
  }
}
