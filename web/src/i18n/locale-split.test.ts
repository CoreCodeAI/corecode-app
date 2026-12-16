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
import fs from 'node:fs'
import path from 'node:path'

import { describe, expect, test, vi } from 'vitest'

import {
  localeParts,
  splitLocale,
} from '../../scripts/i18n-locale-split-loader.mjs'
import { localePartsFor } from './core-routes'
import zh from './locales/zh.json'

const parts = localeParts(zh.translation)

describe('the locale split for the boot and core pages', () => {
  test('puts every key in exactly one part', () => {
    const split = (['boot', 'core', 'rest'] as const).map(
      (part) => splitLocale(zh, part, parts).translation
    )
    expect(Object.assign({}, ...split)).toEqual(zh.translation)
    expect(split.reduce((n, part) => n + Object.keys(part).length, 0)).toBe(
      Object.keys(zh.translation).length
    )
    for (const part of split) {
      expect(Object.keys(part).length).toBeGreaterThan(0)
    }
  })

  test('boot keeps the keys the sign-in page names, through aliases', () => {
    // The sign-in form (routes/(auth)/sign-in.tsx -> @/features/auth/sign-in).
    expect(parts.get('Sign-in code sent, please check your inbox')).toBe('boot')
  })

  test('core keeps the keys the overview and keys pages name, through lazy imports', () => {
    // The key drawer the keys page mounts.
    expect(parts.get('Successfully created {{count}} API Key(s)')).toBe('core')
    // A chart the dashboard loads with lazy(() => import(...)).
    expect(parts.get('Show cache hit rate for')).toBe('core')
  })

  test('leaves keys only other pages name in rest', () => {
    // The channels page's high-risk retry dialog.
    expect(parts.get('I confirm enabling high-risk retry')).toBe('rest')
  })

  test('keeps settings navigation in core and loads the editor with its route', () => {
    expect(parts.get('Sessions and retries')).toBe('core')
    expect(parts.get('Maximum retries')).toBe('rest')
    expect(parts.get('Auto-retry status codes')).toBe('rest')
    expect(
      localePartsFor(
        '/_authenticated/system-settings/request-policies/$section'
      )
    ).toContain('rest')
  })

  test('keeps all editor translations when a core route imports the editor', () => {
    const read = fs.readFileSync
    const route = path.resolve('src/routes/_authenticated/keys/index.tsx')
    const editor = 'features/system-settings/request-policies/retry-section'
    const source = read(`src/${editor}.tsx`, 'utf8')
    const keys = Object.keys(zh.translation).filter(
      (key) =>
        parts.get(key) === 'rest' &&
        (source.includes(`'${key}'`) || source.includes(`"${key}"`))
    )
    expect(keys.length).toBeGreaterThan(0)
    // Simulate mounting the same editor on /keys without changing its registry.
    const files = vi
      .spyOn(fs, 'readFileSync')
      .mockImplementation((file, options) => {
        const contents = read(file, options)
        return file === route ? `${contents}\nimport '@/${editor}'` : contents
      })
    try {
      const shared = localeParts(zh.translation)
      for (const key of keys) expect(shared.get(key), key).toBe('core')
    } finally {
      files.mockRestore()
    }
  })

  test('reads keys after and inside template literals with substitutions', () => {
    // The model details page names this after interpolated templates.
    expect(parts.get('Copy link to this model')).toBe('rest')
    // The error page names this inside one: `${t('...')} ...`.
    expect(parts.get('Oops! Something went wrong')).toBe('boot')
  })

  test('puts keys no console source names, which the server may send, in core', () => {
    const unnamed = 'A message only the server sends'
    const signIn = 'Sign-in code sent, please check your inbox'
    const split = localeParts({ [unnamed]: '仅服务端', [signIn]: '已发送' })
    expect(split.get(unnamed)).toBe('core')
    expect(split.get(signIn)).toBe('boot')
  })
})
