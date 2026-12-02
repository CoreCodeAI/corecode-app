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

// First-touch acquisition. The static site writes the cc_ft cookie from the
// same rules (scripts/site-seo.mjs injects an identical script); this module
// covers landings on the console itself. The server reads the cookie once, at
// sign-up, and stores it in user_acquisitions.
//
// The cookie is only written when absent: the first landing wins, later utm
// tags never overwrite it. An unreadable cookie is left alone rather than
// replaced, so a corrupt first touch stays unknown instead of crediting a
// later campaign.

export const FIRST_TOUCH_COOKIE = 'cc_ft'

const MAX_AGE_SECONDS = 90 * 24 * 60 * 60
const COOKIE_VALUE_LIMIT = 1024
const FIELD_LIMIT = 100

/** Short keys keep the cookie under 1 KB: utm_source, medium, campaign, term, content, referrer, landing path, unix seconds. */
export type FirstTouch = {
  s: string
  m: string
  c: string
  t: string
  n: string
  r: string
  l: string
  a: number
}

export type FirstTouchLanding = {
  search: string
  referrer: string
  pathname: string
  hostname: string
  nowSeconds: number
}

const UTM_FIELDS = [
  ['utm_source', 's'],
  ['utm_medium', 'm'],
  ['utm_campaign', 'c'],
  ['utm_term', 't'],
  ['utm_content', 'n'],
] as const

function cleanField(value: unknown): string {
  if (typeof value !== 'string') return ''
  return [...value]
    .filter((char) => {
      const code = char.codePointAt(0) ?? 0
      return code >= 32 && code !== 127
    })
    .slice(0, FIELD_LIMIT)
    .join('')
}

function cleanHost(value: unknown): string {
  return cleanField(value)
    .toLowerCase()
    .replaceAll(/[^a-z0-9.:-]/g, '')
}

function cleanPath(value: unknown): string {
  const path = cleanField(value)
  if (!path.startsWith('/')) return ''
  const query = path.search(/[?#]/)
  return query === -1 ? path : path.slice(0, query)
}

function externalHost(referrer: string, siteHostname: string): string {
  if (!referrer) return ''
  let host: string
  try {
    const url = new URL(referrer)
    if (url.protocol !== 'http:' && url.protocol !== 'https:') return ''
    host = url.hostname.toLowerCase()
  } catch {
    return ''
  }
  const own = siteHostname.toLowerCase().replace(/^www\./, '')
  const other = host.replace(/^www\./, '')
  return other === own ? '' : cleanHost(other)
}

export function parseFirstTouchCookie(raw: string): FirstTouch | null {
  if (!raw || raw.length > COOKIE_VALUE_LIMIT) return null
  let data: unknown
  try {
    data = JSON.parse(decodeURIComponent(raw))
  } catch {
    return null
  }
  if (!data || typeof data !== 'object' || Array.isArray(data)) return null
  const fields = data as Record<string, unknown>
  const seconds = Number(fields.a)
  return {
    s: cleanField(fields.s),
    m: cleanField(fields.m),
    c: cleanField(fields.c),
    t: cleanField(fields.t),
    n: cleanField(fields.n),
    r: cleanHost(fields.r),
    l: cleanPath(fields.l),
    a: Number.isFinite(seconds) && seconds > 0 ? Math.floor(seconds) : 0,
  }
}

function serialize(touch: FirstTouch): string {
  return encodeURIComponent(
    JSON.stringify({
      s: touch.s,
      m: touch.m,
      c: touch.c,
      t: touch.t,
      n: touch.n,
      r: touch.r,
      l: touch.l,
      a: touch.a,
    })
  )
}

// Seven 100-character CJK fields would exceed 1 KB, so shrink them until the
// encoded value fits; a real utm tag never reaches this.
export function fitting(
  touch: FirstTouch
): { touch: FirstTouch; value: string } | null {
  for (const limit of [FIELD_LIMIT, 40, 16]) {
    const clipped: FirstTouch = {
      ...touch,
      s: [...touch.s].slice(0, limit).join(''),
      m: [...touch.m].slice(0, limit).join(''),
      c: [...touch.c].slice(0, limit).join(''),
      t: [...touch.t].slice(0, limit).join(''),
      n: [...touch.n].slice(0, limit).join(''),
      r: [...touch.r].slice(0, limit).join(''),
      l: [...touch.l].slice(0, limit).join(''),
    }
    const value = serialize(clipped)
    if (value.length <= COOKIE_VALUE_LIMIT) return { touch: clipped, value }
  }
  return null
}

export function buildFirstTouch(input: FirstTouchLanding): FirstTouch {
  const params = new URLSearchParams(input.search)
  const touch: FirstTouch = {
    s: '',
    m: '',
    c: '',
    t: '',
    n: '',
    r: externalHost(input.referrer, input.hostname),
    // The landing path without its query, so utm parameters never persist in
    // the stored row.
    l: cleanPath(input.pathname),
    a: Math.max(0, Math.floor(input.nowSeconds)),
  }
  for (const [param, key] of UTM_FIELDS) {
    touch[key] = cleanField(params.get(param))
  }
  return touch
}

export type FirstTouchCapture = {
  /** The first touch, new or already stored; null when the stored cookie is unreadable. */
  touch: FirstTouch | null
  /** The cookie to write, or null when one already exists or cannot be made. */
  cookie: string | null
}

/** Reads the existing cookie and returns the first touch plus the cookie to write, if any. */
export function captureFirstTouchValue(
  input: FirstTouchLanding & { cookie: string | null }
): FirstTouchCapture {
  if (input.cookie) {
    return { touch: parseFirstTouchCookie(input.cookie), cookie: null }
  }
  const fitted = fitting(buildFirstTouch(input))
  if (!fitted) return { touch: null, cookie: null }
  return { touch: fitted.touch, cookie: fitted.value }
}

export function readFirstTouchCookie(cookie: string): string | null {
  for (const part of cookie.split(';')) {
    const index = part.indexOf('=')
    if (index === -1) continue
    if (part.slice(0, index).trim() !== FIRST_TOUCH_COOKIE) continue
    return part.slice(index + 1).trim()
  }
  return null
}

/** Writes a touch cookie (cc_ft or cc_lt) with the flags both share. */
export function writeTouchCookie(name: string, value: string): void {
  const secure = window.location.protocol === 'https:' ? '; Secure' : ''
  document.cookie = `${name}=${value}; Max-Age=${MAX_AGE_SECONDS}; Path=/; SameSite=Lax${secure}`
}

let captured: FirstTouch | null | undefined

/** The page load as the capture reads it; read it before the router can redirect. */
export function currentLanding(): FirstTouchLanding {
  return {
    search: window.location.search,
    referrer: document.referrer,
    pathname: window.location.pathname,
    hostname: window.location.hostname,
    nowSeconds: Math.floor(Date.now() / 1000),
  }
}

/** Runs the capture once per page load and writes the cookie when it is the first touch. */
export function initFirstTouch(
  landing: FirstTouchLanding = currentLanding()
): FirstTouch | null {
  if (captured !== undefined) return captured
  const result = captureFirstTouchValue({
    ...landing,
    cookie: readFirstTouchCookie(document.cookie),
  })
  if (result.cookie) writeTouchCookie(FIRST_TOUCH_COOKIE, result.cookie)
  captured = result.touch
  return captured
}

/**
 * The first-touch source, medium and campaign as GA4 event parameters and user
 * properties. A cookie written on a direct visit says "direct"; no cookie at
 * all (an older visitor or a corrupt one) sends nothing and stays unknown.
 */
export function firstTouchEventParams(
  touch: FirstTouch | null = initFirstTouch()
): Record<string, string> {
  if (!touch) return {}
  const params: Record<string, string> = {}
  const source = touch.s || touch.r || 'direct'
  if (source) params.first_source = source
  if (touch.m) params.first_medium = touch.m
  if (touch.c) params.first_campaign = touch.c
  return params
}
