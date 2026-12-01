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
import type { AnyRouter } from '@tanstack/react-router'

let navigated = false

/**
 * Whether the user has moved past the page the console opened on. That page
 * arrives with the document, often with its data already in hand, so an
 * entrance animation only holds it back; later pages animate in.
 */
export function hasNavigated(): boolean {
  return navigated
}

/**
 * Marks the first move to another path after the opening page resolved.
 * Redirects taken while that page loads still belong to it, and so does the
 * router loading the opening location a second time when it mounts.
 */
export function trackFirstNavigation(router: Pick<AnyRouter, 'subscribe'>) {
  let resolved = false
  router.subscribe('onResolved', () => {
    resolved = true
  })
  router.subscribe('onBeforeNavigate', (event) => {
    if (resolved && event.pathChanged) navigated = true
  })
}
