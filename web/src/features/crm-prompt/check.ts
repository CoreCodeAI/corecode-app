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
// Flows that can make a customer a lead (a confirmed payment, an invoice
// application) ask the account-manager prompt to check the server again, so
// it appears without a reload. An event keeps those flows free of the
// prompt's query and its provider.
const CRM_PROMPT_CHECK_EVENT = 'corecode:crm-prompt-check'

export function requestCrmPromptCheck(): void {
  window.dispatchEvent(new Event(CRM_PROMPT_CHECK_EVENT))
}

export function onCrmPromptCheck(listener: () => void): () => void {
  window.addEventListener(CRM_PROMPT_CHECK_EVENT, listener)
  return () => window.removeEventListener(CRM_PROMPT_CHECK_EVENT, listener)
}
