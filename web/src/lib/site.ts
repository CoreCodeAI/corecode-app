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
 * CoreCode fork: which site this console serves. One build serves corecode.live
 * and iskraapi.com; the server says which through its options:
 *
 * - Before the bundle runs, `RenderIndex` writes the options the first paint
 *   needs onto `<html>`: `data-site-theme`, `data-site-default-language` and
 *   `data-site-language-cookie`. Each is absent while its option is empty.
 * - `/api/status` carries the rest: `canvas_studio_url`,
 *   `price_board_currencies` and `console_hidden_surfaces`.
 *
 * A missing attribute or field, which is what a server without these options
 * sends, means CoreCode's behaviour.
 */

/** The one site theme besides CoreCode's own. It is dark-only. */
export const ISKRA_SITE_THEME = 'iskra'

/** The site options `RenderIndex` writes on `<html>`. */
export type SiteAttributes = {
  theme?: string
  defaultLanguage?: string
  languageCookie?: string
}

function attribute(root: HTMLElement, name: string): string | undefined {
  const value = root.getAttribute(name)?.trim()
  return value ? value : undefined
}

export function readSiteAttributes(
  root: HTMLElement | undefined = typeof document === 'undefined'
    ? undefined
    : document.documentElement
): SiteAttributes {
  if (!root) return {}
  return {
    theme: attribute(root, 'data-site-theme'),
    defaultLanguage: attribute(root, 'data-site-default-language'),
    languageCookie: attribute(root, 'data-site-language-cookie'),
  }
}

/** Whether the page carries Iskra's theme. */
export function isIskraSite(): boolean {
  return readSiteAttributes().theme === ISKRA_SITE_THEME
}

/**
 * A CoreCode-only part of the console that a site switches off by naming it
 * in `ConsoleHiddenSurfaces`:
 *
 * - `claude_code_banner`: the pricing page's link to the Claude Code guide.
 * - `model_trace_banner`: the pricing page's ModelTrace fingerprint check,
 *   which reads a file only corecode-infra publishes.
 * - `corecode_docs`: links into the guides under corecode.live/docs/.
 */
export type ConsoleSurface =
  | 'claude_code_banner'
  | 'model_trace_banner'
  | 'corecode_docs'

/** The surfaces `/api/status` names as hidden, as a set. */
export function hiddenSurfaces(
  status: Record<string, unknown> | null | undefined
): ReadonlySet<string> {
  const raw = status?.console_hidden_surfaces
  let list: unknown[] = []
  if (Array.isArray(raw)) list = raw
  else if (typeof raw === 'string') list = raw.split(',')
  return new Set(
    list
      .filter((value): value is string => typeof value === 'string')
      .map((value) => value.trim())
      .filter(Boolean)
  )
}

export function isSurfaceHidden(
  status: Record<string, unknown> | null | undefined,
  surface: ConsoleSurface
): boolean {
  return hiddenSurfaces(status).has(surface)
}

/**
 * Where a general "read the docs" link goes: `corecodePath` under CoreCode's
 * guides, or, on a site that hides `corecode_docs`, its `docs_link` when set
 * and no link (undefined) otherwise.
 */
export function siteDocsUrl(
  status: Record<string, unknown> | null | undefined,
  corecodePath: string
): string | undefined {
  if (!isSurfaceHidden(status, 'corecode_docs')) return corecodePath
  const link = status?.docs_link
  return typeof link === 'string' && link.trim() ? link.trim() : undefined
}
