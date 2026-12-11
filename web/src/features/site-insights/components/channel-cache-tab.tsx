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
import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { cn } from '@/lib/utils'

import { joinSentences, useInsightsFormat } from '../lib'
import type { ChannelCacheInsights, UpstreamCacheGroup } from '../types'
import { channelNamer } from '../upstream'
import { Meter, Panel } from './shared'

/**
 * A token count in short form (49.6亿, 4.3B), its exact figure on hover:
 * a column of billions read to the digit hides the rate it sits beside.
 */
function Tokens(props: { value: number }) {
  const fmt = useInsightsFormat()
  return (
    <span title={fmt.num(props.value)} className='tabular-nums'>
      {fmt.numCompact(props.value)}
    </span>
  )
}

/**
 * The cache rate as a bar and the share it fills, so the column is read by
 * length before its digits. A rate with no input has none to draw.
 */
function CacheRate(props: {
  rate: number | null
  label: string
  strong?: boolean
}) {
  const fmt = useInsightsFormat()
  if (props.rate === null) {
    return <span className='text-muted-foreground'>—</span>
  }
  return (
    <div className='flex items-center justify-end gap-2'>
      <Meter
        value={props.rate * 100}
        label={props.label}
        className='w-14 sm:w-20'
      />
      <span
        className={cn(
          'w-11 text-right tabular-nums',
          props.strong && 'font-semibold'
        )}
      >
        {fmt.pct(props.rate)}
      </span>
    </div>
  )
}

/**
 * The cache view on its own: each billing group's input-weighted cache rate,
 * with its channels under it. The group row carries the group's figures, so
 * the same numbers are not printed twice under an "all channels" label, and
 * every group is listed at once rather than paged.
 */
export function ChannelCacheTab(props: {
  data: ChannelCacheInsights | undefined
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const name = channelNamer(props.data)
  const groups = props.data?.cache_groups ?? []
  const stale = props.data?.stale_hours ?? 0
  const read = groups.reduce((sum, group) => sum + group.cache_read_tokens, 0)
  const input = groups.reduce((sum, group) => sum + group.input_tokens, 0)
  const rateOf = (row: { cache_read_tokens: number; input_tokens: number }) =>
    row.input_tokens > 0 ? row.cache_read_tokens / row.input_tokens : null
  // A group with one channel names it here, where its channel row would be.
  const channelLabel = (group: UpstreamCacheGroup) => {
    if (group.channels.length > 1) {
      return t('{{count}} channels', { count: group.channels.length })
    }
    return group.channels[0] ? name(group.channels[0].channel_id) : ''
  }

  return (
    <Panel
      title={t('Weighted cache rate by group')}
      description={joinSentences(
        input > 0 &&
          t(
            'Cache reads are {{rate}} of all input; groups are listed by input, busiest first.',
            { rate: fmt.pct(read / input) }
          ),
        stale > 0 &&
          t('{{count}} hours are on an older rollup and are left out.', {
            count: stale,
          })
      )}
      help={t(
        'Cache reads over input tokens, summed request by request for customers in each billing group. A request’s input is its uncached prompt, read by the rule billing recorded on it, plus its cache reads and writes, so busy requests weigh more. Hours not yet rebuilt are left out.'
      )}
    >
      {groups.length === 0 ? (
        <p className='text-muted-foreground py-8 text-center text-sm'>
          {t('No group has replayed cache figures in this range yet.')}
        </p>
      ) : (
        <div className='-mx-4 overflow-x-auto'>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className='pl-4'>{t('Group')}</TableHead>
                <TableHead className='text-right'>{t('Requests')}</TableHead>
                <TableHead className='hidden text-right md:table-cell'>
                  {t('Input tokens')}
                </TableHead>
                <TableHead className='hidden text-right md:table-cell'>
                  {t('Cache reads')}
                </TableHead>
                <TableHead className='hidden text-right md:table-cell'>
                  {t('Cache writes')}
                </TableHead>
                <TableHead className='pr-4 text-right'>
                  {t('Weighted cache rate')}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody className='[&>tr]:h-9'>
              {groups.map((group) => {
                const single = group.channels.length === 1
                return (
                  <Fragment key={group.group}>
                    <TableRow className='bg-muted/50 hover:bg-muted/50'>
                      <TableCell className='pl-4'>
                        <span className='flex items-baseline gap-2'>
                          <span className='font-semibold'>{group.group}</span>
                          <span
                            data-table-text='secondary'
                            className='text-muted-foreground truncate'
                          >
                            {channelLabel(group)}
                          </span>
                        </span>
                      </TableCell>
                      <TableCell className='text-right font-semibold whitespace-nowrap'>
                        {fmt.num(group.requests)}
                      </TableCell>
                      <TableCell className='hidden text-right font-semibold whitespace-nowrap md:table-cell'>
                        <Tokens value={group.input_tokens} />
                      </TableCell>
                      <TableCell className='hidden text-right font-semibold whitespace-nowrap md:table-cell'>
                        <Tokens value={group.cache_read_tokens} />
                      </TableCell>
                      <TableCell className='hidden text-right font-semibold whitespace-nowrap md:table-cell'>
                        <Tokens value={group.cache_write_tokens} />
                      </TableCell>
                      <TableCell className='pr-4 text-right'>
                        <CacheRate
                          rate={rateOf(group)}
                          label={t('{{name}} cache rate', {
                            name: group.group,
                          })}
                          strong
                        />
                      </TableCell>
                    </TableRow>
                    {!single &&
                      group.channels.map((channel) => (
                        <TableRow key={channel.channel_id}>
                          <TableCell className='text-muted-foreground pl-8'>
                            {name(channel.channel_id)}
                          </TableCell>
                          <TableCell className='text-right whitespace-nowrap'>
                            {fmt.num(channel.requests)}
                          </TableCell>
                          <TableCell className='hidden text-right whitespace-nowrap md:table-cell'>
                            <Tokens value={channel.input_tokens} />
                          </TableCell>
                          <TableCell className='hidden text-right whitespace-nowrap md:table-cell'>
                            <Tokens value={channel.cache_read_tokens} />
                          </TableCell>
                          <TableCell className='hidden text-right whitespace-nowrap md:table-cell'>
                            <Tokens value={channel.cache_write_tokens} />
                          </TableCell>
                          <TableCell className='pr-4 text-right'>
                            <CacheRate
                              rate={rateOf(channel)}
                              label={t('{{name}} cache rate', {
                                name: name(channel.channel_id),
                              })}
                            />
                          </TableCell>
                        </TableRow>
                      ))}
                  </Fragment>
                )
              })}
            </TableBody>
          </Table>
        </div>
      )}
    </Panel>
  )
}
