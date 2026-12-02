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
import { afterEach, describe, expect, test } from 'vitest'

import {
  captureFirstTouchValue,
  parseFirstTouchCookie,
  type FirstTouchLanding,
} from '../first-touch'
import {
  LAST_TOUCH_COOKIE,
  lastTouchValue,
  writeLastTouch,
} from '../last-touch'

const landing = (
  overrides: Partial<FirstTouchLanding> = {}
): FirstTouchLanding => ({
  search: '',
  referrer: '',
  pathname: '/dashboard',
  hostname: 'corecode.live',
  nowSeconds: 1_800_000_000,
  ...overrides,
})

const touchOf = (value: string | null) => parseFirstTouchCookie(value ?? '')

describe('lastTouchValue', () => {
  test('is the landing when it has a utm tag or an external referrer', () => {
    expect(
      touchOf(
        lastTouchValue(
          landing({
            search: '?utm_source=x&utm_campaign=launch',
            pathname: '/en/',
          })
        )
      )
    ).toMatchObject({ s: 'x', c: 'launch', r: '', l: '/en/', a: 1_800_000_000 })
    expect(
      touchOf(lastTouchValue(landing({ referrer: 'https://www.v2ex.com/t/1' })))
        ?.r
    ).toBe('v2ex.com')
  })

  test('is nothing for a direct or same-site landing, so the previous touch stays', () => {
    expect(lastTouchValue(landing())).toBeNull()
    expect(
      lastTouchValue(landing({ referrer: 'https://corecode.live/pricing' }))
    ).toBeNull()
    expect(
      lastTouchValue(
        landing({ referrer: 'android-app://com.google.android.gm' })
      )
    ).toBeNull()
  })

  test('a provider or mail-client referrer on a sign-in return is not a touch', () => {
    for (const [pathname, referrer] of [
      ['/oauth/github', 'https://github.com/'],
      ['/oauth/linuxdo', 'https://connect.linux.do/'],
      ['/oauth/telegram', 'https://oauth.telegram.org/'],
      ['/oauth', 'https://discord.com/'],
      ['/email-login', 'https://mail.google.com/'],
      ['/user/reset', 'https://mail.qq.com/'],
      ['/sign-in', 'https://oauth.telegram.org/auth'],
      ['/', 'https://accounts.google.com/'],
    ]) {
      expect(
        lastTouchValue(landing({ pathname, referrer })),
        `${pathname} from ${referrer}`
      ).toBeNull()
    }
  })

  test('keeps the utm tags of a sign-in return and drops only its referrer', () => {
    expect(
      touchOf(
        lastTouchValue(
          landing({
            pathname: '/oauth/github',
            referrer: 'https://github.com/',
            search: '?utm_source=x',
          })
        )
      )
    ).toMatchObject({ s: 'x', r: '' })
  })

  test('the same hosts on other pages, and look-alike paths, still count', () => {
    expect(
      touchOf(
        lastTouchValue(
          landing({ pathname: '/', referrer: 'https://github.com/CoreCodeAI' })
        )
      )?.r
    ).toBe('github.com')
    expect(
      touchOf(
        lastTouchValue(
          landing({ pathname: '/en/', referrer: 'https://linux.do/t/1' })
        )
      )?.r
    ).toBe('linux.do')
    expect(
      touchOf(
        lastTouchValue(
          landing({ pathname: '/oauthx', referrer: 'https://github.com/' })
        )
      )?.r
    ).toBe('github.com')
  })

  test('is written on every touch while the first touch stays', () => {
    const existing = encodeURIComponent(
      JSON.stringify({ s: 'youtube', l: '/', a: 1 })
    )
    expect(
      captureFirstTouchValue({
        ...landing({ search: '?utm_source=x' }),
        cookie: existing,
      }).cookie
    ).toBeNull()
    expect(
      touchOf(lastTouchValue(landing({ search: '?utm_source=x' })))?.s
    ).toBe('x')
  })

  test('stays under 1 KB like the first touch', () => {
    const utm = (k: string) => `utm_${k}=${'中'.repeat(100)}`
    const value = lastTouchValue(
      landing({
        search: `?${['source', 'medium', 'campaign', 'term', 'content'].map(utm).join('&')}`,
      })
    )
    expect(value).not.toBeNull()
    expect(value?.length ?? Infinity).toBeLessThanOrEqual(1024)
  })
})

describe('writeLastTouch', () => {
  afterEach(() => {
    document.cookie = `${LAST_TOUCH_COOKIE}=; Max-Age=0; Path=/`
  })

  test('sets cc_lt for a touch and leaves it alone otherwise', () => {
    writeLastTouch(landing({ search: '?utm_source=x' }))
    const written = document.cookie.match(/(?:^|; )cc_lt=([^;]*)/)?.[1] ?? null
    expect(touchOf(written)?.s).toBe('x')
    writeLastTouch(landing())
    expect(
      touchOf(document.cookie.match(/(?:^|; )cc_lt=([^;]*)/)?.[1] ?? null)?.s
    ).toBe('x')
  })
})
