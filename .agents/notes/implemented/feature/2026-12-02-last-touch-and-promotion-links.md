# Agent Note: Last-touch attribution and promotion links

Status: implemented

## Problem

First-touch attribution (2026-11-30) left 158 of the first 190 sign-ups with neither a utm
tag nor a referrer. Promotion-channel invite codes explained 72 of them (66 `magpie`,
6 `v2ex`) and ordinary inviters about 21; 63 had nothing at all. Forum posts, WeChat groups
and QR codes rarely pass a referrer, and nobody could hand out a tagged link without
writing the utm parameters by hand, so they were not used. The first touch also could not
say what finally brought a visitor who first came from somewhere else.

## Decision

- **Last touch in a second cookie, `cc_lt`.** It has `cc_ft`'s format and flags, and is
  overwritten by every landing that has a utm tag or an external referrer. A landing
  without either leaves it alone. `user_acquisitions` gains `last_*` columns written in the
  same post-commit insert. `LastSeenAt` is zero when the browser sent no `cc_lt`, and then
  `LastTouch()` returns the first touch, which is also right for rows from before this
  change. A `cc_lt` without a readable `cc_ft` records nothing, as before.
- **A sign-in return is not a touch.** The OAuth callback pages (`/oauth/<provider>`), the
  emailed sign-in link (`/email-login`), and the password reset page (`/user/reset`) arrive
  from a provider or a mail client. On those paths, and from `oauth.telegram.org`,
  `connect.linux.do` or `accounts.google.com`, the referrer is dropped. Otherwise a magic
  link opened from Gmail would overwrite the campaign that brought the visitor, moments
  before the account is created. The rule uses paths because GitHub is both a sign-in
  provider and a real source of visitors. The static site applies it to its first touch
  as well. `web/src/lib/last-touch.ts` and corecode-infra's `scripts/site-seo.mjs` keep the
  same lists.
- **Columns, not a second row per user.** `user_acquisitions` is keyed by `user_id`;
  changing its primary key through AutoMigrate is not safe, and one row keeps the reads to
  one lookup. The columns are `NOT NULL DEFAULT ''`/`0`, so the old server still inserts
  during a blue/green release.
- **Promotion links, `campaign_links`.** `/c/<slug>` answers a 302 to one of a fixed list
  of landing pages, with the link's tags. The link's tags replace any utm tag on the
  request, and other parameters (an invite code) pass through. An unknown slug goes to `/`.
  A database error answers 503 with `Retry-After`, so the visitor is not dropped on the
  home page without the campaign. An archived link still redirects, because a printed QR
  code may point at it. The `Location` is a path, so it keeps the visitor's host. The hop
  writes no cookie; the landing page's script does.
- **Links are matched to sign-ups by their five tags, not their slug.** The five tags are
  unique together, `content` and `term` are `''` rather than NULL, and slugs and tags are
  never reused or edited. A link can only be archived. The full link and the short link
  therefore report as one row, and the history stays comparable.
- **The vocabulary lives in `model/campaign_link.go`.** Sources and media come from a
  list, changed in review. Campaigns and placements must be lowercase `snake_case`. A tag
  carrying an `@`, a phone-length digit run, a wallet address, an `sk-` key or a long hex
  token is refused. Sources share their names with the promotion channels' invite codes
  (`linuxdo`, `v2ex`), so the growth view counts a link's visitors and the channel's
  invitees in one row.
- **The console writes `cc_lt` from a lazy chunk.** `web/src/lib/last-touch.ts` loads
  after the first render. `__root` reads the landing (`currentLanding`) before the router
  can redirect, and hands it to that chunk. Kept in the entry, it cost the core pages 213
  brotli bytes and put `/sign-in` 89 bytes over budget; lazy, it cost 54. Both modules
  write through one `writeTouchCookie`, which saves the shared flags a second copy. The console's
  `cc_ft` is unchanged. A first landing on a sign-in return page, such as a magic link
  opened on a new phone, still records the mail client as its referrer, as before.
- **`/sign-in`'s first-load budget goes from 355 to 356 KB, with the owner's approval.**
  Every console route puts its definition and its role check in the entry, so the new
  page costs the boot pages too; with the lazy last-touch loader the branch adds about 183
  brotli bytes to `/sign-in` in CI, where main had 140 left. The other two budgets still
  have room.
- **Any administrator makes links; only root reads the figures.** The figures carry paid
  amounts, like site insights. The stats credit each customer created in the window to a
  link, a campaign and a channel (`AcquisitionChannel`), once by first touch and once by
  last touch. Each credit has registrations, payers and the amount paid to date. The two
  answers are shown apart and never added.

## Alternatives considered

- **A second row per user with a `touch` column, as the AlphaFox playbook does.** It
  needs a new primary key on a table that already holds rows, which AutoMigrate does not
  change. One row keeps each read to a single lookup.
- **Store a link id on the touch.** Only short-link visitors would count, and the
  redirect would have to write a cookie itself. Matching by the five tags covers the full
  link too.
- **A third-party link shortener.** It counts clicks only, and cannot be joined with
  sign-ups and payments in this database.
- **Write `cc_lt` from the entry.** It is simpler, but it put `/sign-in` over its
  first-load budget, and raising the budget needs the owner's approval.

## Verification

- Server: `go test ./model ./controller ./router ./middleware -count=1` → ok on SQLite.
  The model tests (`TestCampaign*`, `TestNormalizeCampaignLinkInput`,
  `TestSignupRecordsAcquisition`, `TestUserAcquisitionsGainLastTouchColumns`) also pass on
  Postgres 18. The migration test turns app#429's table into the new one with its rows
  intact. MySQL was not available locally and was skipped. The whole `model` package on
  Postgres fails on main as well (tests share one database), so only the named tests were
  run there.
- Console: `bun run test -- src/features/campaign-links src/lib src/hooks src/i18n
  src/routes` → 36 files, 281 tests; `bun run typecheck` and `bun run lint:check` clean.
  The 54 new keys split 52 `rest` and 2 `core` ('Promotion Links' in the sidebar, and
  'Link not found', which only the server sends).
- First load, local build of main against the branch: `/sign-in` 108 → 54 bytes left,
  `/dashboard/overview` 287 → 193, `/keys` 998 → 904. Main's CI reported 158 bytes left
  on `/sign-in`. Rebased on 0c8681a93, which grew the core pages, the branch was 22 bytes
  over on `/sign-in`; with the shared cookie writer it leaves 29, `/dashboard/overview`
  168 and `/keys` 879. CI measured the same branch 43 bytes over on `/sign-in` (main: 140
  left), 96 left on `/dashboard/overview` and 807 on `/keys`, hence the raise.
- End to end on a local server with SQLite and a real browser: `/c/LD-LAUNCH?aff=magpie&utm_source=evil`
  answered 302 to `/sign-up?aff=magpie&utm_source=linuxdo&…&utm_content=pinned` with
  `no-store` and no cookie. The landing wrote `cc_ft` and `cc_lt`. A later
  `/pricing?utm_source=x…` visit moved only `cc_lt`, and `/oauth/github` with a GitHub
  referrer left it alone. A password sign-up then stored `source=linuxdo`,
  `last_source=x`. The page created `/c/xiaohongshu-spring-sale` from the form, with the
  default medium, a snake_cased campaign, a suggested short name and a QR code. Its figures
  credited the user to the Linux.do link by first touch and to source X by last touch.
