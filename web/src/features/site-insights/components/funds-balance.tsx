/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import { balanceMove, bucketBeforeLogs, walletSpent } from '../finance-analysis'
import { useInsightsFormat } from '../lib'
import { usePartialDays } from '../partial-days'
import type { FinanceInsights } from '../types'
import { BarSeries, Panel } from './shared'

/**
 * Each day's top-ups beside what customers' wallets spent, with the
 * balances owed to them as a line on its own fitted scale: top-ups above
 * spending lift the line, spending above top-ups lowers it.
 */
export function FundsBalancePanel(props: {
  data: FinanceInsights | undefined
  error?: string
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const partialDay = usePartialDays('finance')
  const daily = props.data?.daily ?? []
  const logsSince = props.data?.logs_since
  // Servers before wallet consumption report only all consumption.
  const walletRead = daily.some((day) => day.wallet_consumption_usd != null)
  const signed = (value: number) =>
    value > 0 ? `+${fmt.cny(value)}` : fmt.cny(value)
  const move = balanceMove(daily)
  // The last balance before each day, as the points are read in order.
  let owedBefore: number | undefined
  const spentLabel = walletRead
    ? t('Wallet consumption')
    : t('Consumed at list price')
  return (
    <Panel
      title={t('Top-ups, consumption and balances owed')}
      error={props.error}
      description={
        move
          ? t(
              'Balances owed {{owed}}, {{change}} since the end of {{day}}; top-ups {{topup}}, wallet consumption {{spent}} in between.',
              {
                owed: fmt.cny(move.owed),
                change: signed(move.change),
                day: fmt.day(move.fromDay),
                topup: fmt.cny(move.topup),
                spent: fmt.cny(move.spent),
              }
            )
          : undefined
      }
      help={t(
        'Bars: each day’s top-ups paid, and what customers’ wallets spent at list price, in yuan. Line: the balances customers hold at the end of each day, on its own scale at the right. Top-ups, bonuses, codes and adjustments raise the balances; wallet spending lowers them. Plan usage does not touch them, so it is left out of the bars.'
      )}
    >
      {!props.error && (
        <BarSeries
          grouped
          lineFit
          ariaLabel={t('Daily top-ups, consumption and balances owed')}
          lineLabel={t('Balances owed')}
          series={[
            {
              label: t('Top-ups'),
              format: fmt.cny,
              compact: fmt.cnyCompact,
            },
            { label: spentLabel, format: fmt.cny },
          ]}
          points={daily.map((day) => {
            const spent = walletSpent(day)
            const values = [day.topup, spent]
            const before = owedBefore
            if (day.liability_usd != null) owedBefore = day.liability_usd
            const extra = [
              { label: t('Net inflow'), value: signed(day.topup - spent) },
            ]
            if (day.liability_usd != null && before != null) {
              extra.push({
                label: t('Balances owed, change'),
                value: signed(day.liability_usd - before),
              })
            }
            if (walletRead && day.consumption_usd > spent) {
              extra.push({
                label: t('Paid by plans'),
                value: fmt.cny(day.consumption_usd - spent),
              })
            }
            return {
              key: day.day,
              title: fmt.day(day.day),
              values,
              lineValue: day.liability_usd,
              partial: partialDay(day.day, values),
              missing: bucketBeforeLogs(day.day, 'day', logsSince),
              extra,
            }
          })}
        />
      )}
    </Panel>
  )
}
