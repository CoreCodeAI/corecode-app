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
/**
 * CoreCode fork: a site whose marketing pages live beside the console (Iskra's
 * Next.js site) names a cookie through `data-site-language-cookie` on <html>.
 * The console then shows the language of the page the visitor came from:
 *
 * - that cookie holds the language last shown on the site; every site page
 *   writes its own locale, and the console writes its language on every
 *   change, including ones the site lacks;
 * - `NEXT_LOCALE` is the site's explicit pick, read when that cookie is absent.
 *
 * Without the attribute none of this runs (src/i18n/config.ts).
 */

export const SITE_CHOICE_COOKIE = 'NEXT_LOCALE'

/** The site's locale codes and the console's interface codes they mean. */
const COOKIE_TO_INTERFACE: Record<string, string> = {
  ru: 'ru',
  en: 'en',
  zh: 'zhCN',
  'zh-TW': 'zhTW',
  fr: 'fr',
  ja: 'ja',
  ko: 'ko',
  vi: 'vi',
}

const INTERFACE_TO_COOKIE: Record<string, string> = Object.fromEntries(
  Object.entries(COOKIE_TO_INTERFACE).map(([cookie, code]) => [code, cookie])
)

/** The languages the marketing site has pages in, which `NEXT_LOCALE` names. */
const SITE_PAGE_LANGUAGES = new Set(['ru', 'en', 'zh'])

const YEAR_SECONDS = 31536000

function readCookie(cookies: string, name: string): string | undefined {
  for (const part of cookies.split(';')) {
    const eq = part.indexOf('=')
    if (eq < 0) continue
    if (part.slice(0, eq).trim() === name) {
      return part.slice(eq + 1).trim()
    }
  }
  return undefined
}

/**
 * The interface language the site asks for through `shownCookie`, then
 * `NEXT_LOCALE`, or undefined when neither names one the console serves.
 */
export function siteLanguage(
  cookies: string,
  shownCookie: string
): string | undefined {
  for (const name of [shownCookie, SITE_CHOICE_COOKIE]) {
    const value = readCookie(cookies, name)
    if (value && Object.hasOwn(COOKIE_TO_INTERFACE, value)) {
      return COOKIE_TO_INTERFACE[value]
    }
  }
  return undefined
}

/** The `shownCookie` cookie for an interface language, or undefined for one the site cannot name. */
export function shownLanguageCookie(
  shownCookie: string,
  code: string
): string | undefined {
  if (!Object.hasOwn(INTERFACE_TO_COOKIE, code)) return undefined
  return `${shownCookie}=${INTERFACE_TO_COOKIE[code]}; path=/; max-age=${YEAR_SECONDS}; samesite=lax`
}

/**
 * The `NEXT_LOCALE` cookie for a language the visitor picked in the console,
 * so the marketing site follows the pick; undefined for a language the site
 * has no pages in.
 */
export function siteChoiceCookie(code: string): string | undefined {
  const site = INTERFACE_TO_COOKIE[code]
  if (!site || !SITE_PAGE_LANGUAGES.has(site)) return undefined
  return `${SITE_CHOICE_COOKIE}=${site}; path=/; max-age=${YEAR_SECONDS}; samesite=lax`
}
