# Agent Note: Site options let a second site run this server

Status: implemented

## Problem

Iskra (`iskraapi.com`) is to run this repository's image instead of its own New API fork
([the cross-repository decision](https://github.com/CoreCodeAI/corecode-infra/blob/main/notes/workspace/proposed/architecture/2026-12-21-serve-iskra-from-corecode-app.md)).
The server named CoreCode and linked to corecode.live in every message to AI clients, in
stored error logs, in failed-task reasons and in payment descriptions. The console page's
title, description and colour were CoreCode's whatever the deployment was. The master also
read every enabled channel's upstream bill with the channel's key, which on a deployment
sharing those keys copies the other deployment's traffic into its own database.

## Decision

- **Seven site options, each empty by default** (`setting/system_setting/site.go`):
  `SiteTheme`, `SiteDefaultLanguage`, `SiteLanguageCookie`, `SiteDescription`,
  `CanvasStudioUrl`, `PriceBoardCurrencies`, `ConsoleHiddenSurfaces`. An empty option keeps
  CoreCode's behaviour, so corecode.live, which sets none, is unchanged. Each is validated
  before it is saved, because each reaches every console page or every status answer.
- **`/api/status` carries them** as `site_theme`, `site_default_language`,
  `site_language_cookie`, `canvas_studio_url`, `price_board_currencies` and
  `console_hidden_surfaces`. The lists are `[]` when unset, never `null`.
- **The page renderer marks the `<html>` tag** with `data-site-theme`,
  `data-site-default-language`, `data-site-language-cookie` and `lang`, because the console
  needs them before `/api/status` answers. With a theme set it also writes `SystemName` into
  the title and the theme's colour into `theme-color`. With no theme, language or cookie set it
  returns the page byte for byte.
- **Messages name the site through `SiteName()` and `SiteURL()`.** Every backend message gets
  `{{.SiteName}}` and `{{.SiteURL}}` as template data. While `SiteTheme` is empty they are
  "CoreCode" and `https://corecode.live`, whatever `SystemName` and `ServerAddress` say. Otherwise
  they are the deployment's `SystemName` and `ServerAddress`. Stored log text, failed-task
  reasons and payment descriptions read the same function.
- **`UpstreamCostSyncEnabled` gates the upstream bill reader.** It defaults to `true`, the
  behaviour corecode.live runs. A deployment sharing channel keys sets it to `false`.

## Alternatives considered

- **Reading `SystemName` directly in messages.** corecode.live's wording would then depend on an
  option an operator can edit, and tests built on the default "New API" would change. Tying the
  name to `SiteTheme` keeps CoreCode's text fixed.
- **Placeholders in `index.html` filled by the server.** A console released before the server,
  or served by an older server, would show the placeholders. Rewriting the existing tags only
  when an option is set works with either release order.
- **One "Russian version" switch.** See the cross-repository decision: brand, language and
  currency are separate options so that a later site can mix them.

## Consequences

- Under another theme, messages link to `SiteURL()/docs/api/`, `/docs/api/videos/` and
  `/model/`, pages that only corecode.live serves today. That site must serve those paths or
  the messages need per-site links.
- The site-insights rollup still runs everywhere. It reads and writes only the deployment's
  own database.

## Verification

- `go test ./setting/system_setting/`: the real `web/index.html` comes back unchanged with no
  theme, language or cookie set, and with Iskra's options it carries the attributes, the
  escaped name and description, and `#07060a`. Option validation and list parsing are tested.
- `go test ./i18n/`: with no theme, `relay.unavailable` reads "CoreCode is temporarily
  unavailable…" and the wallet link is corecode.live's. With Iskra's theme, no message in any
  language contains "CoreCode" or "corecode.live".
- `go test ./controller/ ./model/`: `/api/status` sends unset options as `""` and `[]`, and
  saved options and `UpstreamCostSyncEnabled` reach their variables.
