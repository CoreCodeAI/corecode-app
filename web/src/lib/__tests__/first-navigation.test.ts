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
import { describe, expect, it, vi } from 'vitest'

type Listener = (event: { pathChanged: boolean }) => void

function fakeRouter() {
  const listeners = new Map<string, Listener[]>()
  return {
    subscribe: ((event: string, listener: Listener) => {
      listeners.set(event, [...(listeners.get(event) ?? []), listener])
      return () => {}
    }) as never,
    emit(event: string, pathChanged = true) {
      for (const listener of listeners.get(event) ?? []) {
        listener({ pathChanged })
      }
    },
  }
}

async function load() {
  vi.resetModules()
  return import('../first-navigation')
}

describe('the first navigation', () => {
  it('leaves the opening page, its redirects and its reloads unmarked', async () => {
    const { hasNavigated, trackFirstNavigation } = await load()
    const router = fakeRouter()
    trackFirstNavigation(router)

    router.emit('onBeforeNavigate')
    router.emit('onBeforeNavigate')
    router.emit('onResolved')
    router.emit('onBeforeNavigate', false)
    router.emit('onResolved')

    expect(hasNavigated()).toBe(false)
  })

  it('is marked when the user moves to another path', async () => {
    const { hasNavigated, trackFirstNavigation } = await load()
    const router = fakeRouter()
    trackFirstNavigation(router)
    router.emit('onBeforeNavigate')
    router.emit('onResolved')

    router.emit('onBeforeNavigate')

    expect(hasNavigated()).toBe(true)
  })
})
