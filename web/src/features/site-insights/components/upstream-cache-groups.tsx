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

import { cn } from '@/lib/utils'

import { useInsightsFormat } from '../lib'
import type { UpstreamCacheGroup } from '../types'
import {
  cacheGroupRows,
  channelNamer,
  type UpstreamCacheRow,
} from '../upstream'
import { Panel, SimpleTable, type TableState } from './shared'

/**
 * Each billing group's input-weighted cache rate, with its channels below it
 * when it used more than one: cache reads over input, replayed log by log.
 */
export function UpstreamCacheGroups(props: {
  data:
    | {
        cache_groups?: UpstreamCacheGroup[] | null
        channels?: { id: number; name: string }[] | null
      }
    | undefined
  state?: TableState
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const name = channelNamer(props.data)
  const rows = cacheGroupRows(props.data)
  const total = (row: UpstreamCacheRow) =>
    row.channelId === null ||
    rows.filter((other) => other.group === row.group).length === 1
  return (
    <Panel
      title={t('Weighted cache rate by group')}
      help={t(
        'Cache reads over input tokens, summed request by request for customers in each billing group. A request’s input is its uncached prompt, read by the rule billing recorded on it, plus its cache reads and writes, so busy requests weigh more. Hours not yet rebuilt are left out.'
      )}
    >
      <SimpleTable<UpstreamCacheRow>
        rows={rows}
        state={props.state}
        rowKey={(row) => `${row.group}:${row.channelId ?? 'all'}`}
        empty={t('No group has replayed cache figures in this range yet.')}
        section={(row) => ({ key: row.group, label: row.group })}
        columns={[
          {
            key: 'channel',
            label: t('Channel'),
            render: (row) => (
              <span className={cn(!total(row) && 'text-muted-foreground pl-3')}>
                {row.channelId === null
                  ? t('All channels')
                  : name(row.channelId)}
              </span>
            ),
          },
          {
            key: 'requests',
            label: t('Requests'),
            align: 'right',
            render: (row) => (
              <span className='tabular-nums'>{fmt.num(row.requests)}</span>
            ),
          },
          {
            key: 'input',
            label: t('Input tokens'),
            align: 'right',
            render: (row) => (
              <span className='tabular-nums'>{fmt.num(row.input)}</span>
            ),
          },
          {
            key: 'read',
            label: t('Cache reads'),
            align: 'right',
            render: (row) => (
              <span className='tabular-nums'>{fmt.num(row.cacheRead)}</span>
            ),
          },
          {
            key: 'write',
            label: t('Cache writes'),
            align: 'right',
            render: (row) => (
              <span className='tabular-nums'>{fmt.num(row.cacheWrite)}</span>
            ),
          },
          {
            key: 'rate',
            label: t('Weighted cache rate'),
            align: 'right',
            render: (row) => (
              <span
                className={cn('tabular-nums', total(row) && 'font-semibold')}
              >
                {row.cacheRate === null ? '—' : fmt.pct(row.cacheRate)}
              </span>
            ),
          },
        ]}
      />
    </Panel>
  )
}
