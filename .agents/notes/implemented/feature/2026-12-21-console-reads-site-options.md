# Agent Note: The console reads site options to serve a second site

Status: implemented

## Problem

Iskra (`iskraapi.com`) is to serve this console instead of its own New API fork
([the cross-repository decision](https://github.com/CoreCodeAI/corecode-infra/blob/main/notes/workspace/proposed/architecture/2026-12-21-serve-iskra-from-corecode-app.md)).
The server now sends site options
([server note](2026-12-21-site-options-for-a-second-site.md)), but the console
drew CoreCode's brand, followed only the reader's own language picks, priced in
yuan, opened canvas.corecode.live, and linked into corecode.live's guides
whatever the site.

## Decision

- **Every behaviour switches on only when its option arrives.** A missing
  `<html>` attribute or `/api/status` field, which is what an older server and
  corecode.live send, keeps CoreCode's behaviour. `src/lib/site.ts` reads them.
- **Theme.** `data-site-theme="iskra"` makes the console dark-only: the boot
  script in `index.html` and `ThemeProvider` force dark, leave the server's
  `theme-color`, and hide the theme switch. `main.tsx` then imports
  `styles/iskra-theme.ts` (Manrope and Unbounded, `iskra.css`) and the Iskra
  logo, auth shell and AGPL attribution footer by dynamic import, so none of
  it is in CoreCode's first load. Every rule in `iskra.css` is scoped under
  `html[data-site-theme='iskra']`.
- **Language.** `data-site-language-cookie` adds a detector ahead of the
  console's own picks that reads that cookie, then `NEXT_LOCALE`, and writes
  the cookie on every change; a pick in the switcher also writes
  `NEXT_LOCALE` for the languages the marketing site has pages in.
  `data-site-default-language` adds a last detector after the browser's
  languages, so it is a default, not the fallback for a missing string.
- **Currency.** `price_board_currencies` lists the board's currencies, the
  default first; a list naming RUB makes the ruble the base. A ruble base
  offers only the listed currencies, never yuan or HKD, keeps its stored pick
  under its own key, and writes the recharge line, the billing explainer and
  the playground price in rubles. An empty list is CoreCode's yuan base.
- **Creation Studio.** `canvas_studio_url`, when it is an http(s) URL, is the
  origin of the nav link, the sidebar entry and a key's "open in canvas"
  action; otherwise canvas.corecode.live.
- **Hidden surfaces.** `console_hidden_surfaces` names CoreCode-only parts to
  drop: `claude_code_banner` and `model_trace_banner` on the pricing page, and
  `corecode_docs` for links into corecode.live/docs (bill and cache "Learn
  more", the fallback explainer, the playground's "View docs", onboarding and
  the signed-out error page, which use `docs_link` instead when set).
  `mapStatusDataToConfig` stores the list, and the price list, in the
  system-config store, so leaf components read them without a query client.
- **Site name.** The official-status banner and the fallback explainer name
  the site from `system_name` ("CoreCode" by default) instead of a literal.
- **Group text.** `groupText` also looks up Cyrillic text, since Iskra writes
  group descriptions in Russian.

## Alternatives considered

- **Iskra styles in `index.css` under the attribute selector.** They would add
  Iskra's palette, fonts and auth layout to every corecode.live first load.
- **Reading surfaces with `useStatus` in each component.** Leaf components such
  as the bill card render in tests and dialogs without a query client; the
  store needs none.
- **One "Iskra mode" flag.** Brand, language, currency and surfaces are
  separate so another site can mix them, as the server's options are.

## Consequences

- The Magpie import still uses the id `corecode` and `/brand/logo.svg`, and
  the CC Switch balance script names the CoreCode console in Chinese. On Iskra
  both need a per-site value before those setup paths are offered there.
- The Russian text of an Iskra group description is its locale key. All eight
  locale files carry the fifteen on sale (2026-12-24). A description changed in
  `CoreCodeAI/iskra`'s `deploy/new-api/options.json` needs its new text here
  too, or readers in other languages see it in Russian.
- Nothing in the console edits the site options yet; an operator sets them
  through the options API.

## Verification

- `context/__tests__/theme-boot-script.test.ts`: under `data-site-theme` the
  boot script sets `dark` over a saved light pick and leaves `theme-color`.
- `i18n/__tests__/site-language.test.ts`: cookie reading and writing, and the
  start-up language. Without attributes a site cookie is ignored and the
  browser's Japanese wins; with Iskra's attributes the Russian cookie beats a
  cached Chinese pick, and a German browser gets Russian.
- `lib/__tests__/site.test.ts`, `lib/__tests__/status-query.test.tsx`: options
  parsing, empty lists for an older server, docs links kept while shown.
- `price-currency.test.ts`, `price-board.test.tsx`: a ruble site prices
  `₽120` against `Official ₽328` with a `₽20` recharge line and no `¥`;
  CoreCode keeps the `¥1` line and never offers the ruble.
- `canvas-link.test.ts`, `top-nav-links.test.tsx`: an Iskra origin replaces
  canvas.corecode.live; a missing or non-http value keeps it.
- `model-badge.test.tsx`, `bill-summary-card.test.tsx`: with `ISKRA` and
  `corecode_docs` hidden the explainer names ISKRA and has no docs link; the
  existing CoreCode tests still find "CoreCode" and the links.
- `bun run first-load:check` against main: /sign-in 333.7 → 334.6 KB,
  /dashboard/overview 501.4 → 501.9 KB, /keys 583.8 → 584.3 KB. The built
  `index.html` links one stylesheet with no Iskra rules; `iskra.css` is in an
  async chunk.
