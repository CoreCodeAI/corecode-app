# Agent Note: Limit the newcomer plan only when it is bought

Status: implemented

## Problem

From 2026-11-21 a request was not charged to a plan limited per user (the newcomer plans,
`max_purchase_per_user > 0`) when its address or its /24 network already carried other
holders of such a plan. Another plan or the wallet paid it, or it was refused with a 403.
An account that used a gated address stayed gated from every address for 7 days. It was
built against studios that bought the plan through a different proxy for each order and
then sent every account's requests from one place:

- 44 accounts on 117.150.5.21;
- seven accounts rotating through 103.135.100.0/24.

The purchase check could not see either address
([at billing time](2026-11-21-gate-the-newcomer-plan-at-billing-time.md),
[by network and account](2026-11-21-gate-the-newcomer-plan-by-network-and-account.md),
[shared exits](2026-11-22-spare-shared-proxy-exits-in-the-plan-gate.md),
[the customer notice](2026-11-22-tell-the-customer-the-newcomer-plan-is-paused.md)).

On 2026-12-02 customer #3185 bought 新人福利包 for ¥29.9 and was refused from 89.167.172.11.
The 6 other holders on 89.167.172.0/24 were all paying customers, who had paid ¥29.9 to
¥429.9 each, with different inviters and different dates. The block is a shared VPN exit. Only one account without the plan used it, and it had spent $0.26, under the
$20 the shared-exit test needs. From then on the 7-day memory refused #3185 from two
unrelated addresses as well. Over the 30 days before, the gate moved 4,173 requests of 11
plan holders, $804.28, onto their wallets.

## Decision

The owner's rule: a plan limited per user is limited when it is bought. Once bought, its
quota belongs to the buyer, and the address a request comes from never refuses it or moves
it to the wallet.

- `NewBillingSession` no longer consults a gate. The subscription reservation and the
  wallet-overflow checks no longer take an `except` list, and `SubscriptionFunding` lost
  its `except` field.
- Removed: `model/limited_plan_gate.go` (verdict, holder counts, shared-exit test, sticky
  memory in Redis under `limited_plan_gate:sticky:`), `LimitedPlanUseSetting`
  (`limited_plan_use_setting.*`), the `RelayInfo.LimitedPlanGate*` fields, the log markers
  `limited_plan_ip_gate*` and `limited_plan_gate`, and the refusal message
  `quota.limited_plan_gate`.
- Removed with them:
  - the customer notice (`model/limited_plan_notice.go`), the overview and wallet banner,
    and the plan card's "paused" badge;
  - the wallet page's boot prefetch of the notice;
  - the site-insights gate view (`GET /api/site-insights/gate`, the risk tab's panel);
  - 27 locale keys nothing names any more.
- Kept:
  - the purchase checks (`CheckSubscriptionPurchaseFrom`, `limited_plan_address_setting`);
  - the exemptions table, which the purchase check reads;
  - `model/shared_address.go`.
- Kept for the logs written while the gate ran:
  - the usage log's label for a row carrying `limited_plan_gate`;
  - the experience view's `gate_wallet` waste.
- `GET /api/subscription/self/plan-gate` answers `null` until a console release without the
  banner is live. The old console asks for it without suppressing errors, so a 404 during the
  release would show customers an error. Remove it afterwards.
- The gate view goes now: the old console reads it with `errorToast: false` and its
  panel already says when a server lacks the view.

Production turned the gate off the same day (`limited_plan_use_setting.enabled=false`),
before this change. The owner chose not to refund the wallet charges the gate made.

## Alternatives considered

- **Keep the gate and list the VPN block in `SharedExitNetworks`.** It fixes #3185's block
  only. The next shared exit would catch the next buyer in the same way, and the 7-day
  memory would still follow them to every address.
- **Count paying holders as bystanders in the shared-exit test.** It narrows the false
  positives but keeps the rule the owner rejected: a bought plan can still be paused.
- **Keep the code behind the switch, off.** Every billed request would still read the
  option. The notice, the view and the tests would stay to maintain a rule that is not
  wanted.

## Consequences

- The use gate was the only check that caught a studio which buys through rotating proxies
  and uses the plans from one place. That pattern now spends the plans it buys. The purchase
  checks still refuse a buyer whose own earlier requests share addresses with
  `limited_plan_address_setting.threshold` other holders (`farm_enabled`).
- To bring a use-time limit back, take the evidence in the earlier notes as the starting
  point, and do not repeat what failed here. The holder count must not treat paying
  customers on a shared exit as a studio. A pause must not follow an account to unrelated
  addresses.
- After release, the production options `limited_plan_use_setting.enabled`, `.threshold`
  and `.network_threshold` are read by nothing and can be deleted. Sticky keys left in Redis
  expire within 7 days.

## Verification

- `TestABoughtNewcomerPlanPaysFromAnAddressOtherHoldersUse` (service): a buyer with an empty
  wallet, on an address and network six other holders use, is charged to the plan under
  `subscription_first`, `subscription_only` and `wallet_first`. On `origin/main` the same
  test fails with the 403 `quota.limited_plan_gate` refusal.
- `TestPreConsumeUserSubscriptionDatabaseMatrix` (model) covers the restored reservation,
  `HasActiveUserSubscription` and `UserActiveSubscriptionsAllowWalletOverflow` on SQLite,
  MySQL 8.4.13 and PostgreSQL 16.15. Throwaway containers supplied the two servers.
- A grep of the server and console sources finds none of the removed names:
  - `CheckLimitedPlan`, `LimitedPlanUse`, `limited_plan_use`;
  - `PreConsumeUserSubscriptionExcept`, `HasActiveUserSubscriptionExcept`;
  - `GetLimitedPlanNotice`, `GetGateInsights`;
  - `plan-gate-banner`, `usePlanGateNotice`.
