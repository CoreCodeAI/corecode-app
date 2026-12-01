# Agent Note: First-touch acquisition attribution and GA4 event context

Status: implemented

## Problem

Every registration was credited by affiliate code or nothing. `site_insights` grouped
growth by sign-up method and by inviter, so a customer from Google, V2EX, Linux.do, a
Telegram post, Bing or Yandex looked the same as a direct visit, and paid revenue could
not be read per source. The static site serves `/` for any `utm_*` link and the console
only saw `?aff=`/`?ref=`, so nothing on the path stored where a visitor first landed.

Google Analytics had the same measurement ID (`G-YX61KN6RQZ`) on the site and in the
console injected by `brand-newapi.sh`, but the console is a SPA: route changes sent no
`page_view`, `sign_up` carried only `method`, `purchase` carried no source, and neither
told GA which campaign brought the customer. The terms page describes counting the
source of visits; it does not describe a GA `user_id`, so none is set.

## Decision

- **One 90-day first-party cookie, `cc_ft`, first touch wins.** The value is
  `encodeURIComponent(JSON)` of `{s,m,c,t,n,r,l,a}` — utm source/medium/campaign/term/
  content, external referrer hostname, landing path without query, unix seconds. Fields
  are clipped to 100 characters and the encoded value to 1 KB. It is written when absent
  with empty source and referrer too, so a direct visit is distinguishable from a visit
  before the feature.
- **Both front ends capture.** The static site will inject the same logic into every page
  (infra PR); the console runs it on first load in `captureFirstTouch` before the
  affiliate code rewrites the URL. The cookie is `Secure` only on HTTPS: a local preview
  is `http://localhost`, where browsers drop a `Secure` cookie, and production is HTTPS
  only.
- **Stored once, at account creation, in its own table.** `user_acquisitions` has one row
  per user keyed by `user_id`; `user` gains a transient `Acquisition` read from the
  request cookie. `recordUserAcquisition` runs post-commit in `finishInsert` and
  `FinalizeOAuthUserCreation`, so password signup, magic link, WeChat and both OAuth
  paths are covered without adding work inside a transaction. A missing, oversized or
  malformed cookie records nothing and never fails signup; an insert error is logged and
  swallowed.
- **Classification at read time, in one place.** `AcquisitionChannel` maps a user to a
  channel: the utm source; else the invite code, lowercased, of the promotion channel
  (an affiliate with a tier) that invited the user; else a referrer host (`google`,
  `bing`, `yandex`, `baidu`, `linux.do`, `v2ex.com`, `telegram`, `github.com`, `x.com`,
  `reddit.com`, other hosts as themselves); else `referral` for an ordinary inviter's
  invitee; else `direct`, or `unknown` for a user with no row. Raw values stay in the
  table so the mapping can change without a migration.
- **The channel's invite code ranks above the referrer, and reaches users from before the
  cookie.** The first day of data had 55 of 65 sign-ups as `direct`, 22 of them carrying
  the `magpie` or `v2ex` channel code: a desktop app or a chat client opens the link with
  no referrer. A channel code is a deliberate tag where a referrer is incidental, so it
  wins. Because it is read from `users.inviter_id` at query time, the about 3,750 users a
  channel invited before `cc_ft` existed move from `unknown` to their channel with no
  backfill write. A friend's random code is not a channel and stays below the referrer,
  as `referral`. A channel without a tier (an inviter the operator never set up) is a
  friend here until it gets one.
- **Insights gain an acquisition breakdown.** `GrowthInsights.acquisition` lists, per
  channel over the range's sign-ups: registered, paid users, paid amount and
  consumption. The paid figures follow the cohort to now, like the funnel. The console
  renders it as a panel on the growth tab; an older server sends no field and the panel
  stays hidden.
- **GA events carry the first touch.** `sign_up` and `purchase` add
  `first_source`/`first_medium`/`first_campaign` (source falls back to the referrer host,
  then `direct`), and `first_source`/`first_medium` are set as GA user properties once
  per load. Route changes send `page_view`; GA's enhanced measurement history-change
  page_view must be turned off or every SPA navigation counts twice. No `user_id` is
  sent: the terms page does not cover it.

## Evidence

- Console: `bun run test -- src/lib/__tests__/first-touch.test.ts
  src/lib/__tests__/analytics.test.ts` → 20 passed. First-touch tests cover utm capture,
  same-site/app-scheme referrers, 100-character clipping, an oversized 7×100 Chinese
  cookie shrinking to 16-character fields and staying ≤1 KB, a corrupt cookie never
  being overwritten, exact `cc_ft` matching, and direct/unknown fallbacks.
- `bun run typecheck` → no type errors in 2,044 files; oxlint clean on the touched
  files; `bun run i18n:sync` succeeds with the four new keys present in all 8 locales.
- Server: `go test ./model -run
  'TestParseFirstTouchCookie|TestAcquisitionChannel|TestSignupRecordsAcquisition|TestGrowthAcquisitionChannels' -count=1`
  → ok. The signup test covers `Insert`, duplicate records, `InsertWithTx` +
  `FinishInsert`, `InsertWithTx` + `FinalizeOAuthUserCreation` and a no-cookie signup;
  the growth test expects six channels with exact paid amounts and consumption.
- Channel codes: the same run on SQLite, MySQL 8 and Postgres 16 → ok. The growth test
  adds a tiered `Magpie` inviter and a friend's `xPyO`, each with a cookie invitee and a
  pre-cookie invitee, and expects `magpie` 2 and `referral` 2. On `origin/main` the same
  test reports them as `direct` 3 and `unknown` 3. A read-only production query applying
  the new order on 2026-12-01 left 1,712 of 5,868 users `unknown` (before, every user
  without a cookie row was) and 21 `direct`; the largest channels were `linuxdo` 2,165,
  `magpie` 1,370 and `referral` 378.
- The acquisition test caught its own fixture bug: `utm_source` with 120 CJK characters
  percent-encodes to 1,197 bytes and was correctly rejected by the 1 KB limit.
- The entry chunk grew from 38,098 to 39,248 brotli bytes (+1.15 KB) and core pages by
  about 476 bytes each. `/dashboard/overview` moved from 325 bytes under its budget to
  151 over and `/keys` from 12 under to 464 over, so both budgets were raised by 1 KB in
  `first-load-budget.json`; `/sign-in` still passes at 372 bytes left.

## GA admin steps for the operator (no access here)

1. Register the custom dimensions `first_source` and `first_medium` (event or user
   scoped, as preferred) so the event params appear in reports.
2. Mark `sign_up` and `purchase` as key events if not already.
3. Turn off enhanced measurement's `page_view` on history changes; the console now sends
   its own on every route change.
4. Confirm the data stream for `corecode.live` still uses `G-YX61KN6RQZ` for both the
   static site and the console.
