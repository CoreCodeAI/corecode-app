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
import { useQuery } from '@tanstack/react-query'
import { ExternalLink, RefreshCw } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import { getPoolOutlook } from '../api'
import { useInsightsFormat } from '../lib'
import {
  defaultLimit,
  getSub2APILimits,
  SUB2API_LIMITS_KEY,
  useLimitText,
  type LimitTarget,
  type LimitWindow,
} from '../sub2api-limits'
import {
  accountName,
  dailyTotals,
  hourPoints,
  poolSummary,
  sortAccounts,
  upcomingResets,
  weeklyUnused,
  windowLeft,
  type AccountSort,
  type CapacitySource,
  type PoolSummary,
  type ResetRow,
  type UnusedRow,
} from '../sub2api-pool'
import {
  getSub2APIQuota,
  isObservationStale,
  isSnapshotStale,
  isWindowOld,
  parseInstant,
  SUB2API_QUOTA_REFRESH_MS,
  type Sub2APIBlock,
  type Sub2APIQuotaAccount,
  type Sub2APIQuotaPlatform,
  type Sub2APIQuotaWindow,
  type Sub2APISnapshot,
} from '../sub2api-quota'
import { ForecastPanel } from './pool-forecast'
import { RemainingPanel } from './pool-remaining'
import {
  BarSeries,
  Meter,
  MetricGrid,
  Panel,
  ProviderSwitch,
  SimpleTable,
  Verdict,
  type BarPoint,
  type Column,
  type MetricItem,
  type TableSort,
  type Tone,
} from './shared'
import { ConcurrencyLine, LimitLine, LimitsDialog } from './sub2api-limits'

const PLATFORM_NAMES: Record<Sub2APIQuotaPlatform, string> = {
  anthropic: 'Claude',
  openai: 'OpenAI',
}

// Hours of spend the hourly chart reads back.
const CHART_HOURS = 48
// Runway below these many hours reads as a warning, then as danger.
const RUNWAY_WARNING_HOURS = 3
const RUNWAY_DANGER_HOURS = 1

const unix = (ms: number) => Math.floor(ms / 1000)

function ErrorNote(props: { children: ReactNode }) {
  return (
    <p className='text-destructive text-sm' role='alert'>
      {props.children}
    </p>
  )
}

function NoSnapshot(props: { failed: boolean }) {
  const { t } = useTranslation()
  return (
    <div className='grid gap-2'>
      {props.failed ? (
        <ErrorNote>{t('The latest collection failed.')}</ErrorNote>
      ) : null}
      <p className='text-muted-foreground text-sm'>
        {t('No account quota has been collected yet.')}
      </p>
    </div>
  )
}

function useBlockLabel() {
  const { t } = useTranslation()
  const labels: Record<Sub2APIBlock, string> = {
    error: t('Error'),
    disabled: t('Disabled'),
    unschedulable: t('Not schedulable'),
    expired: t('Expired'),
    rate_limited: t('Rate limited'),
    overloaded: t('Overloaded'),
    cooling: t('Cooling down'),
  }
  return (block: Sub2APIBlock) => labels[block] ?? block
}

function StatusBadges(props: { account: Sub2APIQuotaAccount }) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const blockLabel = useBlockLabel()
  const { account } = props
  const until = parseInstant(account.blocked_until)
  return (
    <div className='flex flex-wrap gap-1'>
      {account.available ? (
        <Badge variant='secondary'>{t('Active')}</Badge>
      ) : (
        <Badge variant='outline'>
          {account.blocked ? blockLabel(account.blocked) : t('Inactive')}
        </Badge>
      )}
      {until !== null ? (
        <span className='text-muted-foreground text-xs'>
          {t('Until {{time}}', { time: fmt.time(unix(until)) })}
        </span>
      ) : null}
      {account.needs_reauth ? (
        <Badge variant='destructive'>{t('Needs reauthorization')}</Badge>
      ) : null}
      {account.banned ? (
        <Badge variant='destructive'>{t('Banned')}</Badge>
      ) : null}
      {account.read_failed === true ? (
        <Badge variant='destructive'>{t('Read failed')}</Badge>
      ) : null}
    </div>
  )
}

function WindowCell(props: {
  window: Sub2APIQuotaWindow | null | undefined
  account: Sub2APIQuotaAccount
  now: number
  /** Shows the dollars left under the share used. */
  dollars?: boolean
  /** Shown in place of Unknown when the account reports no such window. */
  emptyLabel?: string
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const { window, account, now } = props
  if (!window) {
    return (
      <span className='text-muted-foreground'>
        {props.emptyLabel ?? t('Unknown')}
      </span>
    )
  }
  const old =
    account.read_failed === true || isWindowOld(window, account.sampled_at, now)
  const reset = parseInstant(window.resets_at)
  const left = props.dollars ? windowLeft(window, now) : null
  const sourceLabel = (source: CapacitySource) => {
    if (source === 'window') return t('measured')
    if (source === 'earlier') return t('last window')
    return t('Sub2API estimate')
  }
  let tone: Tone = 'default'
  if (window.utilization >= 90) tone = 'danger'
  else if (window.utilization >= 70) tone = 'warning'
  return (
    <div className='grid min-w-28 gap-0.5'>
      <span className={cn('tabular-nums', old && 'text-muted-foreground')}>
        {fmt.pct(window.utilization / 100)}
        {props.dollars && window.cost != null ? (
          <span className='text-muted-foreground'>
            {' · '}
            {t('{{amount}} used', { amount: fmt.usd(window.cost) })}
          </span>
        ) : null}
      </span>
      <Meter
        value={window.utilization}
        tone={tone}
        label={t('Used')}
        className='w-24'
      />
      {left ? (
        <span className='text-xs tabular-nums'>
          {t('{{left}} left of {{capacity}}', {
            left: fmt.usd(left.left),
            capacity: fmt.usd(left.capacity),
          })}
          <span className='text-muted-foreground'>
            {' · '}
            {sourceLabel(left.source)}
          </span>
        </span>
      ) : null}
      <span className='text-muted-foreground text-xs'>
        {reset === null
          ? t('No reset time recorded')
          : t('Resets {{time}}', { time: fmt.time(unix(reset)) })}
      </span>
      {old ? (
        <span className='text-xs text-amber-600 dark:text-amber-400'>
          {t('Old reading')}
        </span>
      ) : null}
    </div>
  )
}

function ObservedCell(props: { account: Sub2APIQuotaAccount; now: number }) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const sampled = parseInstant(props.account.sampled_at)
  const old =
    props.account.read_failed === true ||
    isObservationStale(props.account.sampled_at, props.now)
  return (
    <div className='grid gap-0.5'>
      <span className='tabular-nums'>
        {sampled === null ? t('Unknown') : fmt.time(unix(sampled))}
      </span>
      {old ? (
        <span className='text-xs text-amber-600 dark:text-amber-400'>
          {t('Old reading')}
        </span>
      ) : null}
    </div>
  )
}

function hoursText(
  t: ReturnType<typeof useTranslation>['t'],
  hours: number
): string {
  if (hours < 1) {
    return t('{{minutes}} minutes', {
      minutes: Math.max(1, Math.round(hours * 60)),
    })
  }
  if (hours < 48) return t('{{hours}} hours', { hours: hours.toFixed(1) })
  return t('{{days}} days', { days: (hours / 24).toFixed(1) })
}

function usePoolVerdict(summary: PoolSummary, now: number) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const points: string[] = []
  let tone: Tone = 'good'
  if (summary.total === 0) {
    return {
      tone: 'default' as Tone,
      points: [t('No accounts are in the pool.')],
    }
  }
  const blocked = summary.total - summary.available
  if (summary.available === 0) {
    tone = 'danger'
    points.push(t('No account can take traffic now.'))
  } else if (summary.runway !== null && summary.nextReset !== null) {
    const toReset = (summary.nextReset.at - now) / 3_600_000
    if (summary.runway < toReset && summary.runway < RUNWAY_WARNING_HOURS) {
      tone = summary.runway < RUNWAY_DANGER_HOURS ? 'danger' : 'warning'
      points.push(
        t(
          'At the present pace the five-hour quota left lasts {{runway}}, before the next reset in {{reset}}.',
          { runway: hoursText(t, summary.runway), reset: hoursText(t, toReset) }
        )
      )
    } else {
      points.push(
        t('At the present pace the five-hour quota left lasts {{runway}}.', {
          runway: hoursText(t, summary.runway),
        })
      )
    }
  } else if (summary.runway !== null) {
    points.push(
      t('At the present pace the five-hour quota left lasts {{runway}}.', {
        runway: hoursText(t, summary.runway),
      })
    )
  } else {
    tone = 'default'
    points.push(
      t('{{available}} of {{total}} accounts can take traffic.', summary)
    )
  }
  if (blocked > 0 && summary.available > 0) {
    if (tone === 'good') tone = 'warning'
    points.push(
      t('{{count}} accounts take no traffic now.', { count: blocked })
    )
  }
  if (summary.attention > 0) {
    tone = 'danger'
    points.push(
      t('{{count}} accounts need signing in again or are banned.', {
        count: summary.attention,
      })
    )
  }
  if (summary.sized < summary.measured) {
    points.push(
      t(
        '{{count}} accounts have no measured size yet; the dollars left leave them out.',
        { count: summary.measured - summary.sized }
      )
    )
  }
  if (summary.estimated > 0) {
    points.push(
      t(
        '{{count}} accounts are sized by Sub2API’s estimate, the window’s cost over its whole reading; use outside Sub2API makes it read small.',
        { count: summary.estimated }
      )
    )
  }
  if (summary.nextReset !== null) {
    points.push(
      t('Next reset {{time}} on {{name}} gives back {{amount}}.', {
        time: fmt.time(unix(summary.nextReset.at)),
        name: summary.nextReset.name,
        amount: fmt.usd(summary.nextReset.regain),
      })
    )
  }
  return { tone, points }
}

function SummaryCards(props: {
  summary: PoolSummary
  snapshot: Sub2APISnapshot
  platform: Sub2APIQuotaPlatform
  now: number
  stats: boolean
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const { summary } = props
  const trend = hourPoints(props.snapshot.hours, props.platform, props.now, 24)
  const missing = !props.stats
  let schedulableTone: Tone | undefined
  if (summary.available === 0) schedulableTone = 'danger'
  else if (summary.available < summary.total) schedulableTone = 'warning'
  const items: MetricItem[] = [
    {
      label: t('Schedulable accounts'),
      value: `${summary.available} / ${summary.total}`,
      tone: schedulableTone,
      hint: t('{{count}} slots', { count: summary.slots }),
      help: t(
        'Accounts Sub2API can schedule now, of all the accounts on this platform. Slots add up their concurrency.'
      ),
    },
    {
      label: t('5-hour left'),
      value: fmt.usd(summary.left),
      missing: missing || summary.sized === 0,
      featured: true,
      hint:
        summary.sized > 0
          ? t(
              '{{left}} of {{capacity}} · {{sized}} of {{measured}} accounts sized',
              {
                left: fmt.pct(
                  summary.capacity > 0 ? summary.left / summary.capacity : 0
                ),
                capacity: fmt.usd(summary.capacity),
                sized: summary.sized,
                measured: summary.measured,
              }
            )
          : undefined,
      meter:
        summary.capacity > 0
          ? {
              value: summary.left / summary.capacity,
              label: t('5-hour left'),
            }
          : undefined,
      trend: trend
        .filter((point) => point.left !== null)
        .map((point) => ({
          title: fmt.time(unix(point.hour)),
          value: point.left ?? 0,
        })),
      trendFormat: fmt.usd,
      help: t(
        'Logged cost the five-hour windows still hold. An account’s size is the cost Sub2API logged since the window’s first reading over the utilization added since, once at least 3 points are added; use outside Sub2API is not counted as ours. Fable draws more quota per dollar, so a Fable-heavy window reads smaller.'
      ),
    },
    {
      label: t('Spend / hour'),
      value: summary.rate === null ? '-' : fmt.usd(summary.rate),
      missing: missing || summary.rate === null,
      hint:
        summary.runway !== null
          ? t('Lasts {{runway}}', { runway: hoursText(t, summary.runway) })
          : undefined,
      help: t(
        'Cost Sub2API logged per hour over the open hour and the two before it.'
      ),
    },
    // Only when an account reports a weekly window: these accounts have none.
    ...(summary.weekMeasured === 0
      ? []
      : [
          {
            label: t('7-day left'),
            value: summary.weekSized > 0 ? fmt.usd(summary.weekLeft) : '-',
            missing: missing || summary.weekSized === 0,
            hint:
              summary.weekMeasured === 0
                ? t('No 7-day reading')
                : t('{{sized}} of {{measured}} accounts sized', {
                    sized: summary.weekSized,
                    measured: summary.weekMeasured,
                  }),
            help: t(
              'Logged cost the seven-day windows still hold, sized the same way as the five-hour windows.'
            ),
          },
        ]),
    {
      label: t('Today'),
      value: summary.today ? fmt.usd(summary.today.cost) : '-',
      missing: missing || summary.today === null,
      hint: summary.today
        ? t('{{requests}} requests · {{errors}} upstream errors', {
            requests: fmt.num(summary.today.requests),
            errors:
              summary.today.errors === null
                ? '-'
                : fmt.num(summary.today.errors),
          })
        : undefined,
      tone: summary.today?.errors ? 'warning' : undefined,
      help: t(
        'Cost and requests Sub2API logged today on these accounts, in Sub2API’s day.'
      ),
    },
  ]
  return <MetricGrid items={items} />
}

function HourlyPanel(props: {
  snapshot: Sub2APISnapshot
  platform: Sub2APIQuotaPlatform
  now: number
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const hours = hourPoints(
    props.snapshot.hours,
    props.platform,
    props.now,
    CHART_HOURS
  )
  const open = Math.floor(props.now / 3_600_000) * 3_600_000
  const points: BarPoint[] = hours.map((point) => ({
    key: point.hour,
    title: fmt.time(unix(point.hour)),
    axis:
      new Date(point.hour).getHours() % 6 === 0
        ? fmt.clock(unix(point.hour))
        : undefined,
    values: [point.spend ?? 0],
    missing: point.spend === null,
    faded: point.hour === open,
    extra:
      point.left === null
        ? []
        : [
            {
              label: t('5-hour left'),
              value: t('{{amount}} on {{count}} accounts', {
                amount: fmt.usd(point.left),
                count: point.sized,
              }),
            },
          ],
  }))
  return (
    <Panel
      title={t('Spend by hour')}
      description={
        hours.length === 0
          ? t('The hours fill in from the collector’s next runs.')
          : t('Last {{count}} hours', { count: hours.length })
      }
      help={t(
        'Cost Sub2API logged per hour, from the change in each account’s cost today between collections. An hour the collector did not run has no bar.'
      )}
    >
      <div className='p-4'>
        {hours.length > 0 ? (
          <BarSeries
            points={points}
            series={[
              {
                label: t('Logged cost'),
                format: fmt.usd,
                compact: fmt.usdCompact,
              },
            ]}
            ariaLabel={t('Spend by hour')}
          />
        ) : null}
      </div>
    </Panel>
  )
}

function DailyPanel(props: {
  accounts: Sub2APIQuotaAccount[]
  platform: Sub2APIQuotaPlatform
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const days = dailyTotals(props.accounts, props.platform)
  const points: BarPoint[] = days.map((day) => ({
    key: day.date,
    title: day.date,
    axis: day.date.slice(5),
    values: [day.cost],
    extra: [
      { label: t('Requests'), value: fmt.num(day.requests) },
      { label: t('Upstream errors'), value: fmt.num(day.errors) },
      { label: t('Charged to users'), value: fmt.usd(day.userCost) },
      ...day.accounts.slice(0, 5).map((row) => ({
        label: row.name,
        value: fmt.usd(row.cost),
      })),
    ],
  }))
  return (
    <Panel
      title={t('Logged use by day')}
      description={t('Last {{count}} days', { count: days.length })}
      help={t(
        'Cost Sub2API logged on these accounts per day at API prices, with requests, upstream errors and the five accounts that cost most.'
      )}
    >
      <div className='p-4'>
        {days.length > 0 ? (
          <BarSeries
            points={points}
            series={[
              {
                label: t('Logged cost'),
                format: fmt.usd,
                compact: fmt.usdCompact,
              },
            ]}
            ariaLabel={t('Logged use by day')}
          />
        ) : (
          <p className='text-muted-foreground text-sm'>
            {t('No use recorded')}
          </p>
        )}
      </div>
    </Panel>
  )
}

function ResetsPanel(props: {
  accounts: Sub2APIQuotaAccount[]
  platform: Sub2APIQuotaPlatform
  now: number
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const rows = upcomingResets(props.accounts, props.platform, props.now)
  const columns: Column<ResetRow>[] = [
    {
      key: 'at',
      label: t('Resets'),
      render: (row) => (
        <div className='grid gap-0.5'>
          <span className='tabular-nums'>{fmt.time(unix(row.at))}</span>
          <span className='text-muted-foreground text-xs'>
            {hoursText(t, (row.at - props.now) / 3_600_000)}
          </span>
        </div>
      ),
    },
    {
      key: 'account',
      label: t('Account'),
      render: (row) => accountName(row.account),
    },
    {
      key: 'window',
      label: t('Window'),
      render: (row) => (row.window === 'five_hour' ? t('5-hour') : t('7-day')),
    },
    {
      key: 'regain',
      label: t('Gives back'),
      align: 'right',
      render: (row) =>
        row.regain === null
          ? fmt.pct(row.utilization / 100)
          : fmt.usd(row.regain),
    },
  ]
  return (
    <Panel
      title={t('Upcoming resets')}
      help={t(
        'Windows with use in them, soonest reset first. Gives back is the logged cost the reset restores, or the share used when the account has no measured size.'
      )}
    >
      <SimpleTable
        columns={columns}
        rows={rows}
        rowKey={(row) => `${row.account.id}-${row.window}`}
        empty={t('No reset is pending.')}
        card={(row) => (
          <div className='flex items-start justify-between gap-3 text-sm'>
            <div className='grid min-w-0 gap-0.5'>
              <span className='truncate'>{accountName(row.account)}</span>
              <span className='text-muted-foreground text-xs tabular-nums'>
                {row.window === 'five_hour' ? t('5-hour') : t('7-day')} ·{' '}
                {fmt.time(unix(row.at))} ·{' '}
                {hoursText(t, (row.at - props.now) / 3_600_000)}
              </span>
            </div>
            <span className='shrink-0 tabular-nums'>
              {row.regain === null
                ? fmt.pct(row.utilization / 100)
                : fmt.usd(row.regain)}
            </span>
          </div>
        )}
      />
    </Panel>
  )
}

function UnusedPanel(props: {
  accounts: Sub2APIQuotaAccount[]
  platform: Sub2APIQuotaPlatform
  now: number
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const rows = weeklyUnused(props.accounts, props.platform, props.now)
  const weekRead = props.accounts.some(
    (account) => account.platform === props.platform && account.seven_day
  )
  const total = rows.reduce((sum, row) => sum + row.unused, 0)
  let description: string | undefined
  if (!weekRead) {
    description = t('Sub2API reports no 7-day reading for these accounts.')
  } else if (rows.length > 0) {
    description = t('{{amount}} lapses at the present pace.', {
      amount: fmt.usd(total),
    })
  }
  const columns: Column<UnusedRow>[] = [
    {
      key: 'account',
      label: t('Account'),
      render: (row) => accountName(row.account),
    },
    {
      key: 'left',
      label: t('7-day left'),
      align: 'right',
      render: (row) => fmt.usd(row.left),
    },
    {
      key: 'pace',
      label: t('Spending / hour'),
      align: 'right',
      render: (row) => fmt.usd(row.rate),
    },
    {
      key: 'hours',
      label: t('Resets in'),
      align: 'right',
      render: (row) => hoursText(t, row.hours),
    },
    {
      key: 'unused',
      label: t('Unused at reset'),
      align: 'right',
      render: (row) => fmt.usd(row.unused),
    },
  ]
  return (
    <Panel
      title={t('Quota that will expire unused')}
      description={description}
      help={t(
        'Weekly dollars left, less what each account would draw before its reset at its pace over the last day. Route more traffic to the accounts at the top.'
      )}
    >
      <SimpleTable
        columns={columns}
        rows={rows}
        rowKey={(row) => row.account.id}
        card={(row) => (
          <div className='flex items-start justify-between gap-3 text-sm'>
            <div className='grid min-w-0 gap-0.5'>
              <span className='truncate'>{accountName(row.account)}</span>
              <span className='text-muted-foreground text-xs tabular-nums'>
                {t('{{left}} left', { left: fmt.usd(row.left) })} ·{' '}
                {hoursText(t, row.hours)}
              </span>
            </div>
            <span className='shrink-0 tabular-nums'>{fmt.usd(row.unused)}</span>
          </div>
        )}
        empty={
          weekRead
            ? t('All weekly quota is on pace to be used.')
            : t('No 7-day reading')
        }
      />
    </Panel>
  )
}

function AccountsPanel(props: {
  snapshot: Sub2APISnapshot
  platform: Sub2APIQuotaPlatform
  now: number
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const [sort, setSort] = useState<TableSort>({ key: 'schedule', dir: 'asc' })
  const [editing, setEditing] = useState<LimitTarget | null>(null)
  const limitText = useLimitText()
  const limitsQuery = useQuery({
    queryKey: SUB2API_LIMITS_KEY,
    queryFn: getSub2APILimits,
    refetchInterval: SUB2API_QUOTA_REFRESH_MS,
    staleTime: SUB2API_QUOTA_REFRESH_MS,
    meta: { errorToast: false },
  })
  const limits = limitsQuery.data
  const accountLimits = new Map(
    (limits?.accounts ?? []).map((item) => [item.id, item])
  )
  const platformLimits = limits?.platforms.find(
    (item) => item.platform === props.platform
  )
  let limitsNote: string | undefined
  if (platformLimits) {
    limitsNote = t(
      'Accounts stop at these shares used: 5-hour {{fiveHour}}, 7-day {{sevenDay}}.',
      {
        fiveHour: limitText(defaultLimit(platformLimits, '5h')),
        sevenDay: limitText(defaultLimit(platformLimits, '7d')),
      }
    )
    if (platformLimits.concurrency !== null) {
      limitsNote += ` ${t('Concurrency {{limit}} each.', {
        limit: platformLimits.concurrency,
      })}`
    }
  } else if (limitsQuery.isError) {
    limitsNote = t('Usage limits could not be read: {{error}}', {
      error: limitsQuery.error.message,
    })
  }
  const groups = new Map(
    (props.snapshot.groups ?? []).map((group) => [group.id, group.name])
  )
  const accounts = sortAccounts(
    props.snapshot.accounts.filter(
      (account) => account.platform === props.platform
    ),
    sort.key as AccountSort,
    sort.dir,
    props.now
  )
  const onSort = (key: string) =>
    setSort((current) =>
      current.key === key
        ? { key, dir: current.dir === 'asc' ? 'desc' : 'asc' }
        : {
            key,
            dir:
              key === 'name' || key === 'schedule' || key === 'reset'
                ? 'asc'
                : 'desc',
          }
    )
  const groupNames = (account: Sub2APIQuotaAccount) =>
    (account.group_ids ?? [])
      .map((id) => groups.get(id) ?? `#${id}`)
      .join(' · ')

  // Sub2API answers with the limit in force for each account it lets the key see.
  const windowCell = (account: Sub2APIQuotaAccount, window: LimitWindow) => {
    const limit = accountLimits.get(account.id)?.effective[window]
    // A successful reading with a five-hour window and no weekly window
    // belongs to an account that has no weekly limit.
    const noWeeklyLimit =
      window === '7d' &&
      account.five_hour != null &&
      account.seven_day == null &&
      account.read_failed !== true &&
      parseInstant(account.sampled_at) !== null
    return (
      <div className='flex flex-col items-start gap-0.5'>
        <WindowCell
          window={window === '5h' ? account.five_hour : account.seven_day}
          account={account}
          now={props.now}
          dollars
          emptyLabel={noWeeklyLimit ? t('No 7-day limit') : undefined}
        />
        {limit ? (
          <LimitLine limit={limit} onEdit={() => setEditing({ account })} />
        ) : null}
      </div>
    )
  }
  // Live like the limits: the snapshot's number is up to five minutes old.
  const concurrencyCell = (account: Sub2APIQuotaAccount) => {
    const set = accountLimits.get(account.id)
    return set ? (
      <ConcurrencyLine
        limits={set}
        current={account.current_concurrency}
        onEdit={() => setEditing({ account })}
      />
    ) : (
      <span>
        {account.current_concurrency == null
          ? (account.concurrency ?? '-')
          : `${account.current_concurrency}/${
              account.concurrency === 0 ? '∞' : (account.concurrency ?? '-')
            }`}
      </span>
    )
  }
  const limitHint = platformLimits
    ? t(
        '“Stops at” is the share used at which Sub2API stops the account until the window resets. With a range, this window’s draw comes first. Select it to change the account’s limits.'
      )
    : undefined

  const allColumns: Column<Sub2APIQuotaAccount>[] = [
    {
      key: 'name',
      label: t('Account'),
      sortable: true,
      render: (account) => (
        <div className='grid max-w-56 gap-0.5'>
          <span className='truncate' title={accountName(account)}>
            {accountName(account)}
          </span>
          <span className='text-muted-foreground text-xs tabular-nums'>
            #{account.id}
            {groupNames(account) ? ` · ${groupNames(account)}` : ''}
          </span>
        </div>
      ),
    },
    {
      key: 'schedule',
      label: t('Status'),
      sortable: true,
      hint: t(
        'Sorted by schedule order: schedulable first, then the lower priority number.'
      ),
      render: (account) => <StatusBadges account={account} />,
    },
    {
      key: 'left',
      label: t('5-hour window'),
      sortable: true,
      hint: limitHint,
      render: (account) => windowCell(account, '5h'),
    },
    {
      key: 'week',
      label: t('7-day window'),
      sortable: true,
      hint: limitHint,
      render: (account) => (
        // Not a grid: it would let the column shrink below the reading's text.
        <div className='flex flex-col items-start gap-1'>
          {windowCell(account, '7d')}
          {account.seven_day_fable ? (
            <span className='text-muted-foreground text-xs'>
              {t('Fable {{share}}', {
                share: fmt.pct(account.seven_day_fable.utilization / 100),
              })}
            </span>
          ) : null}
          {account.seven_day_sonnet ? (
            <span className='text-muted-foreground text-xs'>
              {t('Sonnet {{share}}', {
                share: fmt.pct(account.seven_day_sonnet.utilization / 100),
              })}
            </span>
          ) : null}
        </div>
      ),
    },
    {
      key: 'slots',
      label: t('Concurrency (current / limit)'),
      align: 'right',
      hint: t(
        'Concurrency, and the scheduling priority; a lower number goes first.'
      ),
      render: (account) => (
        <div className='flex flex-col items-end gap-0.5 tabular-nums'>
          {concurrencyCell(account)}
          <span className='text-muted-foreground text-xs'>
            {account.priority == null ? '' : `P${account.priority}`}
          </span>
        </div>
      ),
    },
    {
      key: 'today',
      label: t('Today'),
      align: 'right',
      sortable: true,
      render: (account) =>
        account.today ? (
          <div className='grid gap-0.5 tabular-nums'>
            <span>{fmt.usd(account.today.cost)}</span>
            <span className='text-muted-foreground text-xs'>
              {t('{{count}} requests', { count: account.today.requests })}
            </span>
            {account.today.upstream_errors ? (
              <span className='text-xs text-amber-600 dark:text-amber-400'>
                {t('{{count}} upstream errors', {
                  count: account.today.upstream_errors,
                })}
              </span>
            ) : null}
          </div>
        ) : (
          <span className='text-muted-foreground'>-</span>
        ),
    },
    {
      key: 'fortnight',
      label: t('14 days'),
      align: 'right',
      sortable: true,
      render: (account) =>
        account.daily ? (
          <span className='tabular-nums'>
            {fmt.usd(account.daily.reduce((sum, day) => sum + day.cost, 0))}
          </span>
        ) : (
          <span className='text-muted-foreground'>-</span>
        ),
    },
    {
      key: 'observed',
      label: t('Observed'),
      render: (account) => <ObservedCell account={account} now={props.now} />,
    },
  ]

  // A weekly column only when an account reports a weekly window.
  const weekRead = accounts.some((account) => account.seven_day)
  const columns = allColumns.filter(
    (column) => weekRead || column.key !== 'week'
  )
  let dialogTitle = t('Default limits for {{provider}} accounts', {
    provider: PLATFORM_NAMES[props.platform],
  })
  if (editing && 'account' in editing) {
    dialogTitle = t('Limits for {{name}}', {
      name: accountName(editing.account),
    })
  }

  return (
    <Panel
      title={t('Pool accounts')}
      help={t(
        'Used is the share of each account’s quota window already spent. Unknown means the provider did not report a value, not zero. An old reading is past its reset time or more than 15 minutes old. Active means Sub2API can schedule the account; its quota may still be fully used.'
      )}
      description={limitsNote}
      actions={
        platformLimits ? (
          <Button
            variant='outline'
            size='sm'
            onClick={() => setEditing({ platform: props.platform })}
          >
            {t('Default limits')}
          </Button>
        ) : null
      }
    >
      <SimpleTable
        columns={columns}
        rows={accounts}
        rowKey={(account) => account.id}
        empty={t('No accounts are in the pool.')}
        sort={sort}
        onSort={onSort}
        faded={(account) => !account.available}
        card={(account) => (
          <div className='grid gap-2'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <span className='min-w-0 truncate text-sm font-medium'>
                {accountName(account)}
              </span>
              <StatusBadges account={account} />
            </div>
            <div className='grid grid-cols-2 gap-3 text-xs'>
              <div className='grid content-start gap-0.5'>
                <span className='text-muted-foreground'>
                  {t('5-hour used')}
                </span>
                {windowCell(account, '5h')}
              </div>
              {weekRead ? (
                <div className='grid content-start gap-0.5'>
                  <span className='text-muted-foreground'>
                    {t('7-day used')}
                  </span>
                  {windowCell(account, '7d')}
                </div>
              ) : null}
            </div>
            <div className='grid grid-cols-3 gap-3 text-xs'>
              <div className='flex flex-col items-start gap-0.5 tabular-nums'>
                <span className='text-muted-foreground'>
                  {t('Concurrency')}
                </span>
                {concurrencyCell(account)}
              </div>
              <div className='grid gap-0.5'>
                <span className='text-muted-foreground'>{t('Today')}</span>
                <span className='tabular-nums'>
                  {account.today ? fmt.usd(account.today.cost) : '-'}
                </span>
              </div>
              <div className='grid gap-0.5'>
                <span className='text-muted-foreground'>{t('Observed')}</span>
                <ObservedCell account={account} now={props.now} />
              </div>
            </div>
          </div>
        )}
      />
      {limits && editing ? (
        <LimitsDialog
          target={editing}
          title={dialogTitle}
          limits={limits}
          accounts={props.snapshot.accounts}
          now={props.now}
          onClose={() => setEditing(null)}
        />
      ) : null}
    </Panel>
  )
}

function MissingNote(props: { missing: string[] }) {
  const { t } = useTranslation()
  if (props.missing.length === 0) return null
  return (
    <div className='rounded-lg border border-amber-500/40 bg-amber-500/5 p-3 text-sm'>
      {props.missing.includes('stats') ? (
        <p>
          {t(
            'The Sub2API key cannot read account stats (accounts.stats.read): dollars left, spend and daily use are missing.'
          )}
        </p>
      ) : null}
      {props.missing.includes('groups') ? (
        <p>
          {t(
            'The Sub2API key cannot read groups (groups.list.read): group names are missing.'
          )}
        </p>
      ) : null}
    </div>
  )
}

function PoolSnapshot(props: {
  snapshot: Sub2APISnapshot
  failed: boolean
  error: string | null
  now: number
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const { snapshot, now } = props
  const counts = (platform: Sub2APIQuotaPlatform) =>
    snapshot.accounts.filter((account) => account.platform === platform).length
  const platforms = (['anthropic', 'openai'] as const).filter(
    (platform) => counts(platform) > 0
  )
  const [chosen, setChosen] = useState<Sub2APIQuotaPlatform | null>(null)
  const platform = chosen ?? platforms[0] ?? 'anthropic'
  const collected = parseInstant(snapshot.collected_at)
  const stale = isSnapshotStale(snapshot.collected_at, now)
  const missing = snapshot.missing ?? []
  const stats = !missing.includes('stats')
  const summary = poolSummary(snapshot.accounts, snapshot.hours, platform, now)
  const verdict = usePoolVerdict(summary, now)
  // Weekly figures only when an account reports a weekly window.
  const weekRead = snapshot.accounts.some(
    (account) => account.platform === platform && account.seven_day
  )

  return (
    <div className='grid gap-4'>
      <div className='flex flex-wrap items-center gap-x-3 gap-y-2 text-xs'>
        {platforms.length > 1 ? (
          <ProviderSwitch
            value={platform}
            items={platforms.map((key) => ({
              key,
              label: PLATFORM_NAMES[key],
              count: counts(key),
            }))}
            onChange={setChosen}
            ariaLabel={t('Provider')}
          />
        ) : null}
        <span className='text-muted-foreground'>
          {t('Collected at {{time}}', {
            time: collected === null ? t('Unknown') : fmt.time(unix(collected)),
          })}
        </span>
        {stale ? <Badge variant='warning'>{t('Stale')}</Badge> : null}
        {props.failed ? (
          <>
            <span className='text-destructive'>
              {t('The latest collection failed.')}
            </span>
            <span className='text-muted-foreground'>
              {t('Figures are from the last successful collection.')}
            </span>
          </>
        ) : null}
        {props.error !== null ? <ErrorNote>{props.error}</ErrorNote> : null}
      </div>
      <MissingNote missing={missing} />
      <Verdict
        tone={verdict.tone}
        text={verdict.points[0]}
        points={verdict.points}
      />
      <SummaryCards
        summary={summary}
        snapshot={snapshot}
        platform={platform}
        now={now}
        stats={stats}
      />
      <AccountsPanel snapshot={snapshot} platform={platform} now={now} />
      {platform === 'anthropic' ? <PoolOutlookPanels /> : null}
      {stats ? (
        <HourlyPanel snapshot={snapshot} platform={platform} now={now} />
      ) : null}
      {weekRead ? (
        <div className='grid gap-4 lg:grid-cols-2'>
          <ResetsPanel
            accounts={snapshot.accounts}
            platform={platform}
            now={now}
          />
          <UnusedPanel
            accounts={snapshot.accounts}
            platform={platform}
            now={now}
          />
        </div>
      ) : (
        <ResetsPanel
          accounts={snapshot.accounts}
          platform={platform}
          now={now}
        />
      )}
      {stats ? (
        <DailyPanel accounts={snapshot.accounts} platform={platform} />
      ) : null}
    </div>
  )
}

/**
 * The Claude pool run forward: what it can spend in the next 5 hours, 24
 * hours and 7 days, and whether that meets each demand forecast, with the
 * accounts to add. The server builds it from the same Sub2API snapshot.
 */
function PoolOutlookPanels() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['site-insights', 'pool-outlook'],
    queryFn: getPoolOutlook,
    refetchInterval: SUB2API_QUOTA_REFRESH_MS,
    staleTime: SUB2API_QUOTA_REFRESH_MS,
    meta: { errorToast: false },
  })
  const outlook = query.data
  if (query.isPending) {
    return <Skeleton className='h-48 w-full rounded-xl' />
  }
  // A server before this release reads the retired engine: nothing to show.
  if (!outlook || !outlook.configured || outlook.source !== 'sub2api') {
    return query.isError ? (
      <Panel
        title={t('Supply and demand')}
        error={t('The pool’s quota ahead could not be read: {{error}}', {
          error:
            query.error instanceof Error
              ? query.error.message
              : String(query.error),
        })}
      >
        {null}
      </Panel>
    ) : null
  }
  if (outlook.error) {
    return (
      <Panel
        title={t('Supply and demand')}
        error={t('The pool’s quota ahead could not be read: {{error}}', {
          error: outlook.error,
        })}
      >
        {null}
      </Panel>
    )
  }
  return (
    <>
      <RemainingPanel outlook={outlook} hideResets />
      <ForecastPanel outlook={outlook} />
    </>
  )
}

function ManagementLink() {
  const { t } = useTranslation()
  return (
    <section className='flex flex-wrap items-center justify-between gap-3 rounded-xl border border-dashed p-4'>
      <div className='grid min-w-0 gap-1'>
        <h2 className='text-sm font-semibold'>{t('Account pool')}</h2>
        <p className='text-muted-foreground text-sm'>
          {t(
            'Start the SSH tunnel with ./tunnel.sh, then sign in to Sub2API to manage accounts.'
          )}
        </p>
      </div>
      <Button
        variant='outline'
        role='link'
        nativeButton={false}
        render={
          <a
            href='http://localhost:8080/admin/accounts'
            target='_blank'
            rel='noopener noreferrer'
          />
        }
      >
        {t('Open Sub2API accounts')}
        <ExternalLink data-icon='inline-end' aria-hidden='true' />
      </Button>
    </section>
  )
}

export function PoolTab() {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: ['site-insights', 'sub2api-quota'],
    queryFn: getSub2APIQuota,
    refetchInterval: SUB2API_QUOTA_REFRESH_MS,
    staleTime: SUB2API_QUOTA_REFRESH_MS,
    meta: { errorToast: false },
  })
  const data = query.data
  const now = Date.now()
  let error: string | null = null
  if (query.isError) {
    error =
      query.error instanceof Error
        ? query.error.message
        : t('Failed to load site insights')
  }

  let body: ReactNode
  if (query.isPending) {
    body = (
      <div
        className='grid gap-3'
        role='status'
        aria-label={t('Loading...')}
        aria-busy='true'
      >
        <Skeleton className='h-16 w-full rounded-lg' />
        <Skeleton className='h-40 w-full rounded-lg' />
      </div>
    )
  } else if (data === undefined) {
    body = <ErrorNote>{error ?? t('Failed to load site insights')}</ErrorNote>
  } else if (!data.configured) {
    body = (
      <p className='text-muted-foreground text-sm'>
        {t('Sub2API is not configured.')}
      </p>
    )
  } else if (data.snapshot === null) {
    body = <NoSnapshot failed={data.failed} />
  } else {
    body = (
      <PoolSnapshot
        snapshot={data.snapshot}
        failed={data.failed}
        error={error}
        now={now}
      />
    )
  }

  return (
    <div className='grid gap-4'>
      <div className='flex items-center justify-between gap-2'>
        <h2 className='text-sm font-semibold'>{t('Account quota')}</h2>
        <Button
          variant='outline'
          size='icon-sm'
          aria-label={t('Refresh')}
          onClick={() => void query.refetch()}
          disabled={query.isFetching}
        >
          <RefreshCw
            className={query.isFetching ? 'animate-spin' : undefined}
            aria-hidden='true'
          />
        </Button>
      </div>
      {body}
      <ManagementLink />
    </div>
  )
}
