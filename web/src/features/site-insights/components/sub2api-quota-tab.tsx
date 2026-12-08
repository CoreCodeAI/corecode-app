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
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

import { useInsightsFormat } from '../lib'
import {
  getSub2APIQuota,
  isObservationStale,
  isSnapshotStale,
  isWindowOld,
  parseInstant,
  quotaCounts,
  SUB2API_QUOTA_REFRESH_MS,
  type Sub2APIQuotaAccount,
  type Sub2APIQuotaCounts,
  type Sub2APIQuotaPlatform,
  type Sub2APIQuotaWindow,
  type Sub2APISnapshot,
} from '../sub2api-quota'
import { Panel, SimpleTable, type Column } from './shared'

const PLATFORM_NAMES: Record<Sub2APIQuotaPlatform, string> = {
  anthropic: 'Claude',
  openai: 'OpenAI',
}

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

function PlatformCounts(props: { name: string; counts: Sub2APIQuotaCounts }) {
  const { t } = useTranslation()
  return (
    <div className='grid gap-1 rounded-lg border p-3'>
      <span className='text-sm font-medium'>{props.name}</span>
      <span className='text-muted-foreground text-xs'>
        {t('{{available}} of {{total}} active', props.counts)}
      </span>
      <span className='text-muted-foreground text-xs'>
        {t('{{measured}} of {{total}} measured', props.counts)}
      </span>
    </div>
  )
}

function StatusBadges(props: { account: Sub2APIQuotaAccount }) {
  const { t } = useTranslation()
  return (
    <div className='flex flex-wrap gap-1'>
      <Badge variant={props.account.available ? 'secondary' : 'outline'}>
        {props.account.available ? t('Active') : t('Inactive')}
      </Badge>
      {props.account.read_failed === true ? (
        <Badge variant='destructive'>{t('Read failed')}</Badge>
      ) : null}
    </div>
  )
}

function QuotaSnapshot(props: {
  snapshot: Sub2APISnapshot
  failed: boolean
  error: string | null
  now: number
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const collected = parseInstant(props.snapshot.collected_at)
  const stale = isSnapshotStale(props.snapshot.collected_at, props.now)
  const accounts = props.snapshot.accounts

  const windowCell = (
    window: Sub2APIQuotaWindow | null,
    account: Sub2APIQuotaAccount
  ) => {
    if (window === null) {
      return <span className='text-muted-foreground'>{t('Unknown')}</span>
    }
    const old =
      account.read_failed === true ||
      isWindowOld(window, account.sampled_at, props.now)
    const reset = parseInstant(window.resets_at)
    return (
      <div className='grid gap-0.5'>
        <span className={cn('tabular-nums', old && 'text-muted-foreground')}>
          {fmt.pct(window.utilization / 100)}
        </span>
        <span className='text-muted-foreground text-xs'>
          {reset === null
            ? t('No reset time recorded')
            : t('Resets {{time}}', {
                time: fmt.time(Math.floor(reset / 1000)),
              })}
        </span>
        {old ? (
          <span className='text-xs text-amber-600 dark:text-amber-400'>
            {t('Old reading')}
          </span>
        ) : null}
      </div>
    )
  }

  const observedCell = (account: Sub2APIQuotaAccount) => {
    const sampled = parseInstant(account.sampled_at)
    const old =
      account.read_failed === true ||
      isObservationStale(account.sampled_at, props.now)
    return (
      <div className='grid gap-0.5'>
        <span className='tabular-nums'>
          {sampled === null
            ? t('Unknown')
            : fmt.time(Math.floor(sampled / 1000))}
        </span>
        {old ? (
          <span className='text-xs text-amber-600 dark:text-amber-400'>
            {t('Old reading')}
          </span>
        ) : null}
      </div>
    )
  }

  const columns: Column<Sub2APIQuotaAccount>[] = [
    {
      key: 'account',
      label: t('Account'),
      render: (account) => (
        <div className='grid gap-0.5'>
          <span className='tabular-nums'>#{account.id}</span>
          <span className='text-muted-foreground text-xs'>
            {PLATFORM_NAMES[account.platform]}
          </span>
        </div>
      ),
    },
    {
      key: 'status',
      label: t('Status'),
      render: (account) => <StatusBadges account={account} />,
    },
    {
      key: 'five_hour',
      label: t('5-hour used'),
      render: (account) => windowCell(account.five_hour, account),
    },
    {
      key: 'seven_day',
      label: t('7-day used'),
      render: (account) => windowCell(account.seven_day, account),
    },
    {
      key: 'observed',
      label: t('Observed'),
      render: observedCell,
    },
  ]

  return (
    <div className='grid gap-4'>
      <div className='flex flex-wrap items-center gap-x-3 gap-y-1 text-xs'>
        <span className='text-muted-foreground'>
          {t('Collected at {{time}}', {
            time:
              collected === null
                ? t('Unknown')
                : fmt.time(Math.floor(collected / 1000)),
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
      <div className='grid gap-3 sm:grid-cols-2'>
        <PlatformCounts
          name='Claude'
          counts={quotaCounts(accounts, 'anthropic')}
        />
        <PlatformCounts
          name='OpenAI'
          counts={quotaCounts(accounts, 'openai')}
        />
      </div>
      <SimpleTable
        columns={columns}
        rows={accounts}
        rowKey={(account) => account.id}
        empty={t('No accounts are in the pool.')}
        card={(account) => (
          <div className='grid gap-2'>
            <div className='flex flex-wrap items-center justify-between gap-2'>
              <span className='text-sm font-medium'>
                #{account.id} · {PLATFORM_NAMES[account.platform]}
              </span>
              <StatusBadges account={account} />
            </div>
            <div className='grid grid-cols-2 gap-3 text-xs'>
              <div className='grid gap-0.5'>
                <span className='text-muted-foreground'>
                  {t('5-hour used')}
                </span>
                {windowCell(account.five_hour, account)}
              </div>
              <div className='grid gap-0.5'>
                <span className='text-muted-foreground'>{t('7-day used')}</span>
                {windowCell(account.seven_day, account)}
              </div>
            </div>
            <div className='grid gap-0.5 text-xs'>
              <span className='text-muted-foreground'>{t('Observed')}</span>
              {observedCell(account)}
            </div>
          </div>
        )}
      />
    </div>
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
      <QuotaSnapshot
        snapshot={data.snapshot}
        failed={data.failed}
        error={error}
        now={now}
      />
    )
  }

  return (
    <div className='grid gap-4'>
      <Panel
        title={t('Account quota')}
        help={t(
          'Used is the share of each account’s quota window already spent. Unknown means the provider did not report a value, not zero. An old reading is past its reset time or more than 15 minutes old. Active means Sub2API can schedule the account; its quota may still be fully used.'
        )}
        actions={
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
        }
      >
        {body}
      </Panel>
      <ManagementLink />
    </div>
  )
}
