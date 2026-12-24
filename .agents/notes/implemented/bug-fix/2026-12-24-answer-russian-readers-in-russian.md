# Agent Note: Answer Russian readers in Russian, and fix what the inspection found in the console

Status: implemented

## Problem

A site inspection on 2026-12-24 read the console and API of a Russian deployment of this
server. API errors and emails had no Russian text, so a Russian client got English. The
price page showed the vendor name `智谱` and the group `MiniMax（官Key）` untranslated, and said
usage is charged in dollars on a site priced in rubles. The overview's setup guide offered an
expired key to copy. Cross-origin responses carried `Access-Control-Allow-Origin: *` together
with `Access-Control-Allow-Credentials: true`, a pair browsers reject.

## Decision

- **Russian is a backend language.** `i18n/locales/ru.yaml` has every key, and `ru` or `ru-*`
  in a saved setting, a console hint, `Accept-Language` or `DEFAULT_LANGUAGE` selects it. A
  hint recorded as `en` for a Russian browser is rewritten on its next console visit.
- **CORS allows no credentials.** Every cross-origin caller sends an API key. The console's
  cookie is same-origin and never needed the header.
- **Vendor names are translated where they are shown**, through `groupText`, with the stored
  name as the key. The stored name also picks icons and orders vendors, so it stays as is.
- **The ruble board says rubles**, by the same `money.base` test its recharge line uses.
- **A markup under 1 has its own explanation.** The old text says a model "costs more to
  serve", which is false when a site's base price is below the vendor's list price.
- **The setup guide skips a key past its expiry.** The server marks a key expired only when
  it is next used, so status alone is not enough.

## Alternatives considered

- **Rename the vendor to Zhipu in `pricing_default.go`** — stored rows and the icon and order
  maps use the Chinese name, and Chinese readers would lose it.
- **Echo the request's origin and keep credentials** — it would let any site send the
  console's cookies to the API.
- **Mark keys expired with a background job** — one more scheduled writer for a condition the
  console can read from the row.

## Verification

- `TestLocalesRenderEveryKey` holds `ru.yaml` to the declared keys; language tests cover a
  Russian header, a saved `ru` and `DEFAULT_LANGUAGE=ru`.
- Console tests cover the expired key, the ruble line on a ruble and a yuan board, and both
  markup texts.
