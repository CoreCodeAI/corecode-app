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

// The last touch: the cc_lt cookie, in cc_ft's format, overwritten by every
// landing with a utm tag or an external referrer; the server stores it beside
// the first touch at sign-up. It loads after the first render, outside the
// entry every page downloads first, so __root passes the landing it read
// before the router could redirect.
//
// A landing back from a sign-in step (an OAuth callback, an emailed sign-in
// link, the Creation Studio's sign-in) is not a touch: its referrer is the provider or the mail client, which
// would replace the campaign that brought the visitor just before the account
// is created. corecode-infra's scripts/site-seo.mjs keeps the same lists.

import {
  buildFirstTouch,
  fitting,
  writeTouchCookie,
  type FirstTouchLanding,
} from '@/lib/first-touch'

export const LAST_TOUCH_COOKIE = 'cc_lt'

const SIGN_IN_RETURN = /^\/(oauth|email-login|studio-sign-in|user\/reset)(\/|$)/
const SIGN_IN_HOST =
  /(^|\.)(oauth\.telegram\.org|connect\.linux\.do|accounts\.google\.com)$/

/** The cc_lt value for this landing, or null when it is not a touch. */
export function lastTouchValue(input: FirstTouchLanding): string | null {
  const touch = buildFirstTouch(input)
  if (SIGN_IN_RETURN.test(input.pathname) || SIGN_IN_HOST.test(touch.r)) {
    touch.r = ''
  }
  const signal = touch.s || touch.m || touch.c || touch.t || touch.n || touch.r
  return signal ? (fitting(touch)?.value ?? null) : null
}

export function writeLastTouch(landing: FirstTouchLanding): void {
  const value = lastTouchValue(landing)
  if (value) writeTouchCookie(LAST_TOUCH_COOKIE, value)
}
