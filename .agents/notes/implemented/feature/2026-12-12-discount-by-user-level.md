# Agent Note: Discount by user level

Status: implemented

## Problem

The operator wants a ladder of user levels: a customer who has paid ¥5,000 in total gets 1%
off every model, rising to 5% off at ¥1,000,000. A level is meant to work like an
achievement: earned once, kept, and lost on moving to another platform.

new-api's user groups can carry a discount through `GroupGroupRatio`, but that option
replaces a token group's ratio for one user group rather than multiplying it. Six levels
across the token groups on sale would be dozens of hand-kept cells: a new group or a changed
group ratio would need every cell rewritten, and a missed cell bills a customer the full
price without anyone noticing. A user's own group also joins their usable groups
(`GetUserUsableGroups`) and keys `TopupGroupRatio`, special usable groups and earlier
operator assignments, so moving customers between level groups would collide with groups
set by hand.

## Decision

- **A level comes from the paid total, not from a group.** `user_level_setting.levels` is a
  list of `{name, min_paid, ratio}`. A user reaches the highest step whose `min_paid` their
  paid total meets. The total is the one the concurrency tiers read
  (`AffiliatePaidMoney`): successful top-ups through a gateway plus recorded offline
  payments (`offline`, `offline_backfill`), in yuan. Refunded orders and purchases paid
  from the wallet do not count. Quota an administrator adds by hand has no top-up row and
  does not count. No schema change.
- **The level multiplies whatever group ratio applies.** `HandleGroupRatio` multiplies
  `GroupRatio`, and `GroupSpecialRatio` when a user-group ratio applies, by the level's ratio,
  so every path that bills from `PriceData.GroupRatioInfo` (text, tiered expressions, images,
  tasks, violation fees) is discounted. That keeps `quota = base × group_ratio` true for every
  reader that divides by the logged ratio. Realtime (`PreWssConsumeQuota`) and task
  recalculation by tokens (`RecalculateTaskQuotaByTokens`) resolve the ratio themselves and
  apply the level the same way.
- **The ladder is empty by default.** Shipping the code changes no bill. Writing the option
  through `PUT /api/option/` turns the levels on; `ValidateUserLevels` refuses a step without a
  name or positive amount, a ratio outside (0, 1], a repeated name or amount, or a higher step
  that costs more than a lower one. `UserLevelFor` also skips any stored step that would bill
  above the group ratio.
- **Customers see the level where it applies.** A consume log's `other` carries
  `user_level` and `user_level_ratio` when a level discounted the request; the console's log
  view does not render them yet, but its `group_ratio` is already the discounted one. The
  pricing page and the token
  group list show a signed-in customer's ratios with the level applied; anonymous readers,
  including `render-pricing.py`, see the plain ratios. The wallet's top-up info returns
  `user_level` (`paid_total`, `levels`), and the wallet shows the current level, every step
  and what is left to pay for the next.
- **A level lasts while the payments do.** Nothing expires a level. Only an order marked
  `refunded` lowers the total; a partial refund leaves the order paid and the level in place,
  as it does for the concurrency tiers.

## Alternatives considered

- **Level user groups with `GroupGroupRatio` cells.** Rejected for the reasons above: a
  replacement ratio per group pair drifts from the group ratios, and a level would take the
  user group away from its other uses.
- **A stored level column.** Rejected: the paid total is already queried and cached, and a
  column would need its own writer at every top-up, refund and offline record, and a
  three-database migration.
- **Count consumption rather than payments.** Not what the operator asked for; payments are
  also a clear target to show on the wallet.

## Consequences

- A level takes effect within `userPaidCacheTTL` (5 minutes) of a payment on each server.
  Opening the wallet refreshes the total on the server that answers.
- Billing a request reads the cached paid total only while a ladder is configured. Without one,
  `CachedUserLevel` reads nothing.
- Margins fall by up to the top level's discount on every group, stacked on top-up bonuses
  and amount discounts.

## Tests

- `TestHandleGroupRatioAppliesUserLevel` (`relay/helper/price_test.go`) bills real top-up
  rows in SQLite: no discount without a ladder, V1 at ¥6,000, V6 from an offline payment, a
  user-group special ratio discounted too, and none for refunded or wallet-paid orders or a
  request without a user. Removing the multiplication fails it on the three discounted
  ratios.
- `TestUserLevelDiscountsTaskRecalculation` (`service/task_billing_test.go`) recalculates a
  task by tokens at full price without a ladder and at 1% off with one; removing that
  multiplication fails it. The Realtime path (`PreWssConsumeQuota`) applies the same
  multiplication but has no test: its token lookup needs `model.InitDB`'s column setup,
  which the service tests do not run.
- `TestValidateUserLevels` and `TestUserLevelForPicksTheHighestReached`
  (`setting/operation_setting/user_level_setting_test.go`).
- `web/src/features/wallet/lib/user-level.test.ts` covers the current level, the next level,
  what is left to pay and the discount label.
