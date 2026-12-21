# Agent Note: Price the on-chain deposit for a second site from options

Status: implemented

The cross-repository design is `corecode-infra`
`notes/workspace/proposed/architecture/2026-12-21-serve-iskra-from-corecode-app.md`. This
note covers the chain deposit's part of it.

## Problem

Iskra (`iskraapi.com`) runs a fork of the same chain deposit. Its fork adds four things:
a TRON network with its own address, an add-funds form priced in rubles, bonus tiers read
in rubles, and notices sent to the root user instead of Feishu. To serve Iskra from this
repository, each of those has to exist here. With CoreCode's options, CoreCode must keep
the same credited quota, the same bonus, the same notices and the same wallet.

## Decision

- **Two pricing options, both empty by default.** `ChainDepositAmountOptions` (`[]`) lists the
  form's presets in the display currency. `ChainDepositBonusTiers` (`{}`) maps a
  display-currency amount to a bonus fraction. `GetTopUpInfo` returns both, or `null` while
  they are unset. The display type does not gate anything, because CoreCode can show a
  custom currency too.
- **One tier mechanism.** An empty `ChainDepositBonusTiers` reads the site's `AmountBonus`
  tiers at the credited units, as before. A non-empty one reads its own tiers at the
  display-currency amount of the dollars received, floored. Both apply the user's contract
  rate (`BonusTiersWithContractIn`). `ChainDepositBonusRate` is added on top in both cases.
  Iskra's fork has no on-chain bonus, so Iskra sets `ChainDepositBonusRate` to `0`. With
  `Price` equal to `USDExchangeRate`, Iskra's credited quota is unchanged.
- **TRON is gated in the app.** `ChainDepositTronEnabled` (default `false`) turns it on.
  Off, a `tron` total is refused like any token outside the allow-list, as on main: an
  alert, no credit, and the pass goes on. The address answer also drops the service's
  `tron` network. On, `tron/USDT` at 6 decimals is credited, and a network can carry its
  own `address`. The dialog shows an EVM and a TRON tab only when the answer lists such a
  network. Without one, the dialog renders as before, with the same warnings and notes.
  On the TRON tab, the amount lines name USDT only, because TRON credits only USDT.
- **The root user gets notices only when asked.** A third option, `ChainDepositNotifyRoot`
  (default `false`), also sends every credit notice and alert to the root user's
  notification channel, with the first line as the subject. Feishu still gets them while
  `NowPaymentsFeishuWebhook` is set. An empty webhook does not turn the root notice on:
  that would start notices on any site whose webhook happens to be empty.
- **`top_ups.money` is in the site's currency.** The credit writes `money` as dollars times
  `USDExchangeRate`, as main does. On a deployment whose `USDExchangeRate` is not 1, that
  is another currency: on Iskra, rubles. Iskra's current code writes dollars. Iskra's
  existing chain-deposit rows are in dollars, and the cutover converts them; the cutover
  checklist in iskra#28 owns that step.
- **Rounding.** Iskra's fork computes the quota as `floor(dollars × QuotaPerUnit)`. This
  code goes through `money / Price` first, so an 18-decimal amount can come out at most one
  quota unit lower. CoreCode already credits that way on main.
- **Subscription prices are not converted.** CoreCode shows a plan's `price_amount` in
  yuan. Iskra's fork reads it as dollars and converts it to rubles. No option in this
  change can tell the two apart safely, so that part is left to the console's site options.

## Verification

- `go test ./controller/ -run ChainDeposit -count=1`: 32 pass on SQLite. The new table tests
  price Iskra's deposits at each tier edge (121.95 and 121.96 USD, 609.75 and 609.76,
  1219.51 and 1219.52) and CoreCode's 5, 9.99, 10 and 17.5 USD deposits in CNY, USD and
  custom displays. Setting the display flag to `false` fails the three Iskra tests.
- `bunx vitest run src/features/wallet`: the dialog test pins CoreCode's dialog without
  TRON, the TRON tab, and the display-amount mode. Allowing tabs for a single address
  fails the CoreCode test.
- `TestChainDepositRefusesTronUntilEnabled`: off, a TRON total raises the alert and is not
  credited while the BSC total after it is; on, it is accepted.
  `TestChainDepositShowsTronAndIskraWalletOptions` checks that the address answer hides
  TRON while the option is off.
- The dialog test "on the TRON tab, a display amount asks for USDT only".
- `TestChainDepositNoticesGoToRootOnlyWhenAsked`: by default an empty webhook sends nothing
  to the root user. Sending the root notice on an empty webhook fails it.
