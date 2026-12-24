# Agent Note: Write mail in the language the console is shown in

Status: implemented

## Problem

The registration code is mailed before an account exists, so its language came from the
browser's `Accept-Language` alone. A reader who opened the Russian console in a Chinese or
English browser got the code in Chinese or English. The sign-in link, the password reset and
API errors had the same gap for a user who saved no language.

## Decision

- **The server reads the console's `i18next` cookie before `Accept-Language`.** The console
  writes that cookie on every load and language change (`web/src/i18n/config.ts`).
  `i18n.RequestLang` is the one reader, used by the middleware, `StatedLang` and the language
  hint. A saved language still wins, and an API client, which sends no cookie, is unaffected.
- **A console language without a backend locale reads as English**, as a header does.

## Alternatives considered

- **Send `Accept-Language` from the console's HTTP client** — a `web/`-only change does not
  change the server image's tag, and a deployment that serves the console embedded in that
  image would not receive it. Requests made outside the client would also miss it.
- **Mail in the site's default language** — a reader who switched the console to English would
  get Russian.

## Verification

- `TestBackendMessageLanguage` covers the cookie against the header, a saved language and a
  language without a locale; `TestRememberLanguageHint` covers the hint.
