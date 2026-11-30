# Agent Note: Add the Pelican Test page to the customer console

Status: implemented

## Problem

Every 30 minutes a scheduler asks each of the three GPT groups (GPT, GPT 福利 and
GPT（UltraFast）) to draw a pelican riding a bicycle. GPT and UltraFast use `gpt-6.2-sol`;
GPT 福利 does not offer it and uses `gpt-6.1-sol`. The answers are
written on the host as `/pelican/data.json` plus one HTML/SVG file per run under
`/pelican/runs/<slug>/<yyyyMMddTHHmmssZ>.html`, and every new api container mounts that
directory read-only at `/pelican`. Operators can read the files on the box; customers had no
way to compare the artwork.

The obvious console page would fetch the stored answer and render it. That is unsafe here:
the console authenticates API calls with a bearer token kept in browser storage
(`middleware/auth.go` classifies the `Authorization` header as a dashboard token), so any
model-written HTML rendered on the console origin could read that token and act as the
user. The page needed the artwork without ever giving model output the console's origin.

## Decision

- **Two authenticated endpoints**, registered in `router/api-router.go` beside the other
  console routes with `middleware.UserAuth()` and `middleware.DisableCache()`:
  `GET /api/pelican` returns `data.json` inside the usual `{success, data}` envelope, and
  `GET /api/pelican/runs/:slug/:file` returns one stored answer.
- **A missing data file is not an error.** `PELICAN_DIR` (default `/pelican`) is empty on a
  fresh deployment, so `GetPelican` answers success with `groups: []` and the page shows
  its empty state. Malformed JSON is an error, and unreadable files log and answer
  `pelican data is unavailable`, so a broken writer is visible to operators rather than
  quietly looking like "no data".
- **Run paths are validated before any join**: slug `^[a-z]{1,32}$` and file
  `^\d{8}T\d{6}Z\.html$`; anything else is a 404 with no filesystem touch. Reads are capped
  at 1 MiB (data.json at 4 MiB) and an oversized or missing file is also a 404.
- **Run HTML is served as data, not as a page**: `text/plain; charset=utf-8` with
  `X-Content-Type-Options: nosniff` and `Content-Security-Policy: sandbox`. Opening the URL
  directly shows inert source; even if a browser ignored the type, the CSP sandbox keeps it
  in an opaque origin.
- **The console renders it only inside a sandboxed frame**: `web/src/features/pelican`
  follows the service-status feature. Cards use an IntersectionObserver (`rootMargin`
  200px) so the answer is fetched only near the viewport, through the session-authenticated
  axios client, cached under `['pelican', 'run', slug, file]`; the frame is
  `<iframe srcdoc sandbox="allow-scripts" referrerpolicy="no-referrer">` with no
  `allow-same-origin`, drawn at 1024x768 and scaled to the card by CSS transform and a
  ResizeObserver. The enlarged dialog reuses the same query key, so it opens without a
  second fetch.
  The dialog is rendered beside `SectionPageLayout`, not inside it: the layout keeps only
  its Title/Actions/Content/Breadcrumb children and drops the rest, so the first release,
  which nested it, never opened the enlarged view on a click.
- **The page mirrors the fastaitoken layout**: title, description and a variability
  disclaimer; tabs `All groups` plus one per group with its run count; a thin 96-slot
  success/failure strip per group (clicking a slot opens that run); the latest 20 runs
  newest-first with model, local date/time, duration and output tokens; failed runs show
  their error. The selected group is a validated `?group=` search param.
- **Each group's drawings are one horizontal row**, not a wrapping grid: a native
  `overflow-x: auto` row, so trackpads, touch, shift+wheel and arrow keys (the row is
  focusable) scroll it, and `hooks/use-drag-scroll.ts` adds mouse dragging. A mouse press
  becomes a drag after 5px and then does not open the card it started on. There are no
  previous/next buttons. A grid stacked 20 cards per group into five rows, pushing the next
  group far down; one row per group keeps all three groups on screen to compare. The first
  row was the shared Embla carousel; it ignores trackpad and wheel scrolling, so on a Mac the
  row only moved by clicking its buttons or dragging, which felt like a click-through
  gallery rather than a row.
  Each card is `flex-basis: min(80%, 22rem)`, inline (`PELICAN_CARD_STYLE`), and so is the
  row's style: on a phone the next card peeks in, and the row adds no Tailwind class to the
  stylesheet every console page loads (`/keys` had 131 bytes of first-load room).
- **The model is per group and per run**, not one for the page: `data.json` gives each
  group its `model` and each run the model it asked for. The header names the group's model
  and each card its run's, so 福利's 6.1 drawings are never labelled 6.2.
- **Strings live in i18n**: 21 new keys added to all eight locales (`en`, `fr`, `ja`, `ko`,
  `ru`, `vi`, `zh`, `zh-TW`), so the locale test needs no fallback.
- **The sidebar entry** sits beside Service Status (`Bird` icon, `/pelican`); no sidebar
  config mapping is needed because unmapped URLs are visible by default.

## Evidence

`controller/pelican_test.go` builds a real gin router and asserts the envelope: an empty
directory and a missing directory both answer success with a non-nil empty `groups`; a valid
`data.json` decodes equal to the written document; malformed JSON answers
`success: false` with `pelican data is malformed`; a stored run comes back byte-identical
with the three headers; and eight path shapes (`/runs/../data.json`, `%2F`, `%2E%2E%2F`,
nested slugs, uppercase slug, `data.json`, lowercase timestamp, `.html.bak`) all answer 404
with no data in the body. `validPelicanRunPath` rejects `..`, `/`, empty slugs, 33-character
slugs and newlines, and accepts a 32-character slug. `readPelicanFile` returns
`errPelicanFileTooLarge` one byte over the cap.

The web tests cover the strip maths (96 slots, right-aligned, dropping the oldest, all-empty
without runs; latest 20 newest-first), seconds formatting (`92.9s`, `-`), the empty page,
two group sections with 25 runs summarised as "20 of the last 25 runs succeeded", 20 cards,
the dialog opening from a card, and the tab click writing `?group=` through the router. The
page test's layout mock drops non-slot children like the real layout, so a dialog nested
inside `SectionPageLayout` fails the dialog test.

## Costs

Each visible card costs one request of 5–60 KB; the query cache and the 200px margin keep
that bounded to what the customer scrolls past. The row clips its overflow, so a card off to
the side fetches only once it is dragged into view; the margin applies vertically only.
`data.json` is re-polled every five
minutes, so a fresh run appears without a reload. Serving as `text/plain` means the file
can never be used as a same-origin page even if someone links it, at the price of a
`text/plain` response instead of `text/html` for direct inspection.

## Alternatives considered

- **Serving the run as `text/html`** with a sandbox CSP header. Direct navigation would be
  inert, but any embedding or future proxy change could re-enable the console origin, and
  the bearer token makes that failure expensive. `text/plain` plus `nosniff` fails closed.
- **Inlining the SVG into the DOM.** It would avoid an iframe but gives model markup
  direct access to the document, cookies and storage.
- **Rendering thumbnails server-side.** It would add an image pipeline for documents that
  are already small, and the frame needs scripts enabled to animate the drawing.

## Verification

- `go test ./controller/... -run Pelican`: 32 passed (case and subtests) in one package;
  `go vet ./controller/` and `gofmt -l` clean.
- Console: `bun run typecheck` (2,055 files, no errors), `bunx vitest run
  src/features/pelican src/i18n/locales.test.ts` (17 passed), `bun run lint:check` (no new
  findings), `bun run format` applied, `bun run build` regenerated `src/routeTree.gen.ts`
  with the new route.
