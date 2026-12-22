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
import { afterEach, describe, expect, it } from 'vitest'

import {
  hiddenSurfaces,
  isIskraSite,
  isSurfaceHidden,
  readSiteAttributes,
  siteDocsUrl,
} from '../site'

const root = document.documentElement

afterEach(() => {
  for (const name of [
    'data-site-theme',
    'data-site-default-language',
    'data-site-language-cookie',
  ]) {
    root.removeAttribute(name)
  }
})

describe('readSiteAttributes', () => {
  it('is empty on a page without site options, which is CoreCode', () => {
    expect(readSiteAttributes()).toEqual({
      theme: undefined,
      defaultLanguage: undefined,
      languageCookie: undefined,
    })
    expect(isIskraSite()).toBe(false)
  })

  it('reads the options the server writes on <html>, ignoring blank ones', () => {
    root.setAttribute('data-site-theme', 'iskra')
    root.setAttribute('data-site-default-language', ' ru ')
    root.setAttribute('data-site-language-cookie', '')
    expect(readSiteAttributes()).toEqual({
      theme: 'iskra',
      defaultLanguage: 'ru',
      languageCookie: undefined,
    })
    expect(isIskraSite()).toBe(true)
  })
})

describe('hidden surfaces', () => {
  it('hides nothing when the status names none', () => {
    expect(hiddenSurfaces(null).size).toBe(0)
    expect(hiddenSurfaces({}).size).toBe(0)
    expect(isSurfaceHidden({}, 'corecode_docs')).toBe(false)
  })

  it('reads a list or a comma string', () => {
    const status = {
      console_hidden_surfaces: ['claude_code_banner', ' corecode_docs '],
    }
    expect(isSurfaceHidden(status, 'claude_code_banner')).toBe(true)
    expect(isSurfaceHidden(status, 'corecode_docs')).toBe(true)
    expect(isSurfaceHidden(status, 'model_trace_banner')).toBe(false)
    expect(
      isSurfaceHidden(
        { console_hidden_surfaces: 'model_trace_banner,corecode_docs' },
        'model_trace_banner'
      )
    ).toBe(true)
  })
})

describe('siteDocsUrl', () => {
  it('keeps CoreCode guides, even beside a docs link, while they are shown', () => {
    expect(siteDocsUrl(null, '/docs')).toBe('/docs')
    expect(siteDocsUrl({ docs_link: 'https://example.com' }, '/docs')).toBe(
      '/docs'
    )
  })

  it('uses the site docs link, else nothing, once they are hidden', () => {
    const hidden = { console_hidden_surfaces: ['corecode_docs'] }
    expect(siteDocsUrl(hidden, '/docs')).toBeUndefined()
    expect(
      siteDocsUrl(
        { ...hidden, docs_link: ' https://iskraapi.com/docs ' },
        '/docs'
      )
    ).toBe('https://iskraapi.com/docs')
  })
})
