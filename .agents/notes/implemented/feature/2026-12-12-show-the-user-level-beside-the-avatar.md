# Agent Note: Show the user level beside the avatar

Status: implemented

## Problem

User levels ([discount by user level](2026-12-12-discount-by-user-level.md)) are meant to
work like an achievement, but a customer saw their level only in a small card on the wallet,
below the balance, with a thin bar whose steps were too narrow to read once the ladder had
six levels. Nothing outside the wallet said a customer had a level at all.

## Decision

- **The signed-in user carries their level.** `buildSelfUserData` adds `user_level`
  (`{name, ratio}`, or `null` below the first level or without a ladder), read through
  `model.CachedUserLevel`, so the layout knows the level without the wallet's top-up info.
- **The avatar wears a badge.** The header avatar shows the level name as a small pill on its
  corner, and the profile menu shows the same pill with the discount, linking to the wallet.
  The trigger's accessible name is the display name and the level.
- **The wallet card is a level track.** A level medallion, the level and its discount as the
  heading, the line saying what is left to pay, and a 充值升级 button that scrolls to the
  top-up form. Below, a track gives every level an equal column with its mark at the centre
  (`userLevelTrackProgress`), filled to the paid total, so the low levels still show movement
  on a ¥5,000 to ¥1,000,000 ladder. Reached marks carry a check, the next one is ringed.
- **The top-up presets name the level they reach** (`userLevelAfterPaying`), beside the
  concurrency hint.

## Consequences

- The avatar badge and menu row sit in the layout every core page loads, which is close to
  its first-load budget. They use only classes the stylesheet already has (the built CSS is
  byte-identical to main's), reuse the core locale key `{{percent}}% OFF`, and format the
  discount inline instead of importing the wallet's level module, which the bundler would
  otherwise move into the shared chunk. `/keys` costs 138 bytes and keeps 99 to spare locally.
- `/api/user/self` and the login response read the paid-total cache while a ladder is
  configured; a miss costs one indexed sum.

## Tests

- `TestSelfUserDataCarriesUserLevel` (`controller/admin_user_concurrency_test.go`): no level
  without a ladder, V2 for ¥25,500 with one.
- `web/src/features/wallet/lib/user-level.test.ts` pins the track positions and the level a
  payment reaches.
