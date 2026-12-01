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
  `POST /api/user/auth/refresh` with `{"prefetch": [...]}`: the first requests
  of the overview, the keys page, the wallet or the usage logs, the sidebar's
  balance (except on a phone, where the sidebar mounts only when opened), and
  the header's two. After the
  session rotates, `RefreshAuth` serves each URL through the router with the
  new access token (`controller/auth_boot_prefetch.go`) and returns the bodies
  under `prefetch`, keyed by URL. `index.html` hands them to
  `takeBootData` as before.
- **The usage logs reuse the range the script picked.** Their default range
  ends an hour after the moment it is computed, so `index.html` stores it in
  `__bootRequests.timeRange`, and `getDefaultTimeRange` returns it while it is
  less than 10 s old.
- **Every reader of a URL gets its boot response, until a write.** The sidebar
  and a page's own panel can read the same URL in separate queries. Boot data
  now stays readable for its 10 s, and any request through `api` other than a
  `GET` drops it (`dropBootData`), so a read after a change goes to the server.
- **Only listed read paths are served.** A URL must be a path with no scheme,
  host, fragment or escaped path, and its path must be one of thirteen `GET`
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
- **Prefetch every page's data.** The pages were chosen from the new-api
  `web` log lines, which record each page load's path: on 2026-12-01 the
  signed-in pages loaded most often were the overview, the wallet, the usage
  logs and the keys page. The wallet's top-up history and payment amount, and
  the logs' filter options, wait for their own requests.
- **Prefetch an administrator's logs.** The script does not know the role, so
  an administrator landing on the usage logs gets the user's own logs
  prefetched and unused; the page sends `/api/log` itself.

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

The wallet, the usage logs and the sidebar's balance were added later, measured
the same way against `main` with the overview and keys prefetch, warm, 12
paired runs. "Data" is when the last of the page's first data requests
answered, the refresh included:

| Page | Metric | Before | After | Faster |
|---|---|---|---|---|
| `/wallet` | Data | 583 ms | 381 ms | 12/12 |
| `/wallet` | Largest contentful paint | 588 ms | 428 ms | 12/12 |
| `/usage-logs/common` | Data | 573 ms | 374 ms | 12/12 |
| `/keys` | Data | 592 ms | 377 ms | 12/12 |

- API requests after the refresh, median: wallet 8 → 1 (the payment amount,
  which needs the top-up settings), usage logs 8 → 4 (the filter options and
  the spend breakdown), keys 4 → 2.
- Before boot data could be read more than once, the sidebar took the
  subscriptions and the wallet's and logs' own panels asked again.
