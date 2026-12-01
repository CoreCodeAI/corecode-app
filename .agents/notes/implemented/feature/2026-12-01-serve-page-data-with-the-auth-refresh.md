# Agent Note: Serve a signed-in page's data with the auth refresh

Status: implemented

## Problem

A warm visit to a console page made three serial round trips before it could
show data: the HTML, the auth refresh, then the page's data requests. The data
requests need the access token the refresh returns, and the console keeps that
token only in memory (`2026-10-28-overlap-console-boot-requests.md`). From the
mainland each trip costs about 170 ms, and the server handles each request in
5 to 15 ms (production p50), so the third trip was almost all network.

Two more requests followed the first render: `/api/notice` and
`/api/feedback/self/unread` from the header, and `/api/user/self` from the
balance cards, which asked for the user the refresh had just returned.

## Decision

- **The refresh request carries the page's data URLs, and the server answers
  them in the refresh response.** `index.html` sends
  `POST /api/user/auth/refresh` with `{"prefetch": [...]}`: the overview's six
  requests or the keys page's token list, plus the header's two. After the
  session rotates, `RefreshAuth` serves each URL through the router with the
  new access token (`controller/auth_boot_prefetch.go`) and returns the bodies
  under `prefetch`, keyed by URL. `index.html` hands them to
  `takeBootData` as before.
- **Only listed read paths are served.** A URL must be a path with no scheme,
  host, fragment or escaped path, and its path must be one of eight `GET`
  routes. At most 10 URLs, a 4 KB body, and 300 ms: a request that answers later
  or with anything but a `200` JSON body is left out, and the page requests it
  itself. A malformed body never fails the refresh.
- **The served requests carry what the page's own requests would.** The client
  IP, `Host` and headers are copied, the cookie is dropped and the new access
  token is set, so the same middleware, rate limits and audit apply.
- **`useSelf` starts from the user in the auth store**, dated by the new
  `userUpdatedAt`, and asks again only once that is older than its 30 s stale
  time.
- **The page the console opens on no longer plays entrance animations.**
  `hasNavigated()` (`lib/first-navigation.ts`) turns true at the first move to
  another path after the opening page resolved, and the components in
  `page-transition.tsx` pass `initial={false}` until then. With the data in
  hand at the first render, the cards' 300 ms fade had become the last thing
  between the visitor and the page.

## Why

- Keeping the access token across page loads would remove the refresh from the
  chain for reloads only, and it puts a bearer token where page scripts can read
  it after the tab closes.
- A separate boot endpoint that checks the refresh cookie without rotating it
  would race the rotation and widen what the refresh cookie can do. The prefetch
  runs only after a successful rotation and returns nothing the returned access
  token could not read.
- Either release order works: an old server ignores the body and returns no
  `prefetch`, and `index.html` then fetches each URL with the token as before.

## Alternatives considered

- **Stream the refresh and the data as separate chunks.** The relay and edge
  buffer differently, and the gain over waiting for the slowest of these
  handlers (tens of milliseconds) is small.
- **Prefetch every page's data.** Only the overview and keys pages were
  measured; other pages keep their own requests.

## Consequences

- The refresh answers after the slowest prefetched request, at most 300 ms
  later. In production the slowest, `/api/log/self`, has a p99 of 145 ms.
- Each prefetched request still runs the engine's whole middleware chain: it
  is logged, counted by the API rate limit and audited as its own request.

## Verification

Two local servers, one from `main` and one from this change, each with its own
copy of one SQLite database and behind a Caddy proxy on HTTP/2 with TLS. Chrome
emulated 170 ms of latency and 600 KB/s, signed in as a returning common user
with three keys. Runs alternated between the two servers in shuffled order, a
fresh profile each run; warm runs loaded the page once first. "Ready" is the
first moment the page shows its data: on the overview, no skeleton left in
`main`; on the keys page, the first key's row. Medians, with the runs where
the change was faster:

| Page | Metric | Before | After | Faster |
|---|---|---|---|---|
| `/dashboard/overview`, warm | Ready | 561 ms | 410 ms | 12/12 |
| `/dashboard/overview`, warm | Largest contentful paint | 600 ms | 416 ms | 12/12 |
| `/keys`, warm | Ready | 565 ms | 419 ms | 12/12 |
| `/keys`, warm | Largest contentful paint | 868 ms | 632 ms | 12/12 |
| `/dashboard/overview`, cold | Largest contentful paint | 1820 ms | 1504 ms | 10/10 |
| `/keys`, cold | Largest contentful paint | 1868 ms | 1848 ms | 9/9 |

- On a warm overview the page made 12 API requests before; it now makes
  three: the status, the setup check and the refresh.
- With only the prefetch, the warm overview's largest contentful paint went
  from 584 ms to 720 ms although its data showed 150 ms sooner: the cards now
  mounted with their data and faded in over it. Skipping the opening page's
  entrance animation removed that.
- In the browser, the opening page's cards render at full opacity, and after a
  click to `/keys` the table fades in over about 150 ms.
- A cold visit waits on the bundle download, which this change does not touch.
