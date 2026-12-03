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
import { describe, expect, test } from 'vitest'

import {
  buildFirstTouch,
  captureFirstTouchValue,
  firstTouchEventParams,
  parseFirstTouchCookie,
  readFirstTouchCookie,
  type FirstTouchLanding,
} from '../first-touch'

type CaptureLanding = FirstTouchLanding & { cookie: string | null }

const landing = (overrides: Partial<CaptureLanding> = {}): CaptureLanding => ({
  search: '',
  referrer: '',
  pathname: '/dashboard',
  hostname: 'corecode.live',
  nowSeconds: 1_800_000_000,
  cookie: null,
  ...overrides,
})

const cookieOf = (touch: object): string =>
  encodeURIComponent(JSON.stringify(touch))

describe('buildFirstTouch', () => {
  test('keeps the utm tags and the landing path without its query', () => {
    const touch = buildFirstTouch(
      landing({
        search:
          '?utm_source=google&utm_medium=cpc&utm_campaign=launch&utm_term=claude+api&utm_content=banner&aff=ABCD',
        pathname: '/en/',
      })
    )
    expect(touch).toEqual({
      s: 'google',
      m: 'cpc',
      c: 'launch',
      t: 'claude api',
      n: 'banner',
      r: '',
      l: '/en/',
      a: 1_800_000_000,
    })
  })

  test('records an external referrer hostname and ignores same-site or malformed referrers', () => {
    expect(
      buildFirstTouch(
        landing({ referrer: 'https://www.google.com/search?q=corecode' })
      ).r
    ).toBe('google.com')
    expect(
      buildFirstTouch(landing({ referrer: 'https://corecode.live/pricing' })).r
    ).toBe('')
    expect(
      buildFirstTouch(landing({ referrer: 'https://www.corecode.live/' })).r
    ).toBe('')
    expect(buildFirstTouch(landing({ referrer: 'not a url' })).r).toBe('')
    expect(
      buildFirstTouch(
        landing({
          referrer: 'android-app://com.google.android.googlequicksearchbox',
        })
      ).r
    ).toBe('')
  })

  test('clips every field to 100 characters', () => {
    const touch = buildFirstTouch(
      landing({
        search: `?utm_source=${'a'.repeat(150)}`,
        pathname: `/${'p'.repeat(150)}`,
      })
    )
    expect(touch.s).toHaveLength(100)
    expect(touch.l).toHaveLength(100)
  })
})

describe('captureFirstTouchValue', () => {
  test('writes a direct landing too, so direct is distinguishable from unknown', () => {
    const result = captureFirstTouchValue(landing({ cookie: null }))
    expect(result.touch).toEqual({
      s: '',
      m: '',
      c: '',
      t: '',
      n: '',
      r: '',
      l: '/dashboard',
      a: 1_800_000_000,
    })
    const cookie = result.cookie ?? ''
    expect(cookie).not.toBe('')
    expect(parseFirstTouchCookie(cookie)).toEqual(result.touch)
  })

  test('the second visit keeps the first touch and writes nothing', () => {
    const first = captureFirstTouchValue(
      landing({ search: '?utm_source=google', cookie: null })
    )
    const second = captureFirstTouchValue(
      landing({ search: '?utm_source=twitter', cookie: first.cookie })
    )
    expect(second.cookie).toBeNull()
    expect(second.touch?.s).toBe('google')
  })

  test('leaves an unreadable cookie alone instead of crediting a later campaign', () => {
    const result = captureFirstTouchValue(
      landing({ search: '?utm_source=twitter', cookie: 'not-json' })
    )
    expect(result.touch).toBeNull()
    expect(result.cookie).toBeNull()
  })

  test('shrinks fields until the encoded cookie fits 1 KB', () => {
    const result = captureFirstTouchValue(
      landing({
        search: `?utm_source=${'源'.repeat(100)}&utm_medium=${'介'.repeat(100)}&utm_campaign=${'动'.repeat(100)}&utm_term=${'词'.repeat(100)}&utm_content=${'容'.repeat(100)}`,
        pathname: `/${'路'.repeat(100)}`,
        cookie: null,
      })
    )
    expect(result.cookie?.length ?? Infinity).toBeLessThanOrEqual(1024)
    expect(result.touch?.s).toHaveLength(16)
  })
})

describe('parseFirstTouchCookie', () => {
  test('sanitizes a stored value', () => {
    const touch = parseFirstTouchCookie(
      cookieOf({
        s: 'google',
        r: 'Bad Host<script>.Example.COM',
        l: '/docs?utm_source=x',
        a: '17',
      })
    )
    expect(touch?.r).toBe('badhostscript.example.com')
    expect(touch?.l).toBe('/docs')
    expect(touch?.a).toBe(17)
  })

  test('rejects values that are not a first touch', () => {
    expect(parseFirstTouchCookie('')).toBeNull()
    expect(parseFirstTouchCookie('%zz')).toBeNull()
    expect(parseFirstTouchCookie(cookieOf([]))).toBeNull()
    expect(parseFirstTouchCookie('a'.repeat(1025))).toBeNull()
  })
})

describe('readFirstTouchCookie', () => {
  test('finds cc_ft among other cookies without matching a longer name', () => {
    expect(readFirstTouchCookie('a=1; cc_ft=hello; cc_ft_extra=no')).toBe(
      'hello'
    )
    expect(readFirstTouchCookie('cc_ft_extra=no; b=2')).toBeNull()
  })
})

describe('firstTouchEventParams', () => {
  test('sends the source, medium and campaign', () => {
    const touch = parseFirstTouchCookie(
      cookieOf({ s: 'v2ex', m: 'community', c: 'launch' })
    )
    expect(firstTouchEventParams(touch)).toEqual({
      first_source: 'v2ex',
      first_medium: 'community',
      first_campaign: 'launch',
    })
  })

  test('falls back to the referrer hostname, then direct, and sends nothing without a first touch', () => {
    expect(
      firstTouchEventParams({
        s: '',
        m: '',
        c: '',
        t: '',
        n: '',
        r: 'linux.do',
        l: '/',
        a: 1,
      })
    ).toEqual({
      first_source: 'linux.do',
    })
    expect(
      firstTouchEventParams({
        s: '',
        m: '',
        c: '',
        t: '',
        n: '',
        r: '',
        l: '/',
        a: 1,
      })
    ).toEqual({
      first_source: 'direct',
    })
    expect(firstTouchEventParams(null)).toEqual({})
  })
})
