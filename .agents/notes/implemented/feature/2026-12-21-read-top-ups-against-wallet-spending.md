# Agent Note: Read top-ups against wallet spending beside balances owed

Status: implemented

## Problem

The finance tab drew balances owed as a line on the daily revenue chart
([2026-12-18 note](2026-12-18-plot-customer-balances.md)), but consumption was
only in each bar's readout, so the chart could not show why the balances moved.
The line was also scaled from zero: with ¥35K owed and daily moves of a few
hundred yuan, it ran flat along the top. Customer consumption at list price
includes usage that plans paid for, which never touches a wallet, so it was
also the wrong figure to read beside the balances.

## Decision

- **A full-width panel, "Top-ups, consumption and balances owed", follows the
  finance summary.** Each day has two bars, top-ups paid and wallet
  consumption, and balances owed is a line on its own axis at the right. A day
  whose top-up bar is taller than its spending bar lifts the line.
- **`FinanceDay.wallet_consumption_usd` is the part of customer consumption
  that wallets paid**, summed from `InsightUserHour.WalletQuota`. A console
  reading an older server, which omits the field, uses `consumption_usd` and
  labels the bar "Consumed at list price".
- **`BarSeries` gains `lineFit`**, which scales the line from a rounded step
  below its lowest value. Without it the line is drawn exactly as before.
- **Each bar's readout gives the net inflow, the change in balances owed since
  the last sampled day, and the plan-paid part.** The panel's description
  compares the balance change over the range with the top-ups and wallet
  spending of the days that moved it.
- **The revenue chart no longer draws the balance line**, so it is drawn only
  once.

## Alternatives considered

- Computing the gap between the balance change and top-ups minus spending, to
  stand for gifts, codes and adjustments. Top-ups are money paid, not credit
  issued; balances sum only positive wallets; and the day's balance is its last
  hourly sample, not midnight. The residual would mix those differences, so it
  is not shown.
- Bars of all customer consumption. Plan usage would make spending look larger
  than what drew down the balances.

## Verification

- `TestFinanceRecognizesRevenueAsItIsEarned` fixes the daily wallet
  consumption at 11 and 5, which add up to the payer's 15 and the buyer's
  unpaid wallet dollar, with plan and gift usage left out.
  `TestSiteInsightsDatabaseMatrix` covers the field on each dialect.
- `finance-tab.test.tsx` checks the line breaks at missing days, the readouts,
  the description, the older-server fallback, and that the revenue chart has no
  line. With `lineFit` removed, the fitted-span assertion fails: the line moves
  0.8% of the plot height instead of more than 50%.
- Checked in a browser against a local stub at 1,440 and 390 px. A 40-point
  pointer sweep showed a readout at every point, and the page did not scroll
  sideways at 390 px.
