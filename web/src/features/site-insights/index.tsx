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
import { useIsFetching, useQuery, useQueryClient } from '@tanstack/react-query'
import { getRouteApi } from '@tanstack/react-router'
import { RefreshCw } from 'lucide-react'
import { Fragment, lazy, Suspense, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'

import {
  getDayProfile,
  getInsights,
  getPoolOutlook,
  getUpstreamRunway,
  getPoolUsage,
  VIEW_MAX_DAYS,
  type InsightsView,
} from './api'
import type { CapacityVendor } from './components/capacity-tab'
import { LogsNote } from './components/insight-kit'
import { SectionMenu } from './components/section-menu'
import { revealPanel } from './components/sections'
import {
  HOURLY_MAX_DAYS,
  INSIGHTS_PRESETS,
  INSIGHTS_TAB_GROUPS,
  OVERVIEW_VIEWS,
  POOL_REFRESH_CHOICES,
  previousRange,
  rangeStart,
  readPoolRefresh,
  sourceState,
  STALE_VIEW_SECONDS,
  TODAY_DAYS,
  useInsightsFormat,
  writePoolRefresh,
  type InsightsRangeInfo,
  type InsightsSources,
  type SourceState,
  type InsightsTab,
} from './lib'
import { InsightsSpanContext } from './partial-days'
import type {
  EngineOutlook,
  LogsSince,
  PoolProvider,
  PoolUsage,
  UpstreamRunway,
} from './types'

const route = getRouteApi('/_authenticated/site-insights/')

// Each tab's code loads when the tab is first opened or pointed at: the page
// opens on one tab, and the other nine wait until they are wanted.
const TAB_MODULES = {
  overview: () => import('./components/overview-tab'),
  capacity: () => import('./components/capacity-tab'),
  pool: () => import('./components/pool-tab'),
  quality: () => import('./components/quality-tab'),
  upstream: () => import('./components/upstream-tab'),
  finance: () => import('./components/finance-tab'),
  growth: () => import('./components/growth-tab'),
  activity: () => import('./components/growth-tab'),
  experience: () => import('./components/experience-tab'),
  channels: () => import('./components/channels-tab'),
  risk: () => import('./components/risk-tab'),
  personas: () => import('./components/personas-tab'),
} satisfies Record<InsightsTab, () => Promise<unknown>>

const OverviewTab = lazy(() =>
  TAB_MODULES.overview().then((module) => ({ default: module.OverviewTab }))
)
const CapacityTab = lazy(() =>
  TAB_MODULES.capacity().then((module) => ({ default: module.CapacityTab }))
)
const PoolTab = lazy(() =>
  TAB_MODULES.pool().then((module) => ({ default: module.PoolTab }))
)
const QualityTab = lazy(() =>
  TAB_MODULES.quality().then((module) => ({ default: module.QualityTab }))
)
const UpstreamTab = lazy(() =>
  TAB_MODULES.upstream().then((module) => ({ default: module.UpstreamTab }))
)
const FinanceTab = lazy(() =>
  TAB_MODULES.finance().then((module) => ({ default: module.FinanceTab }))
)
const GrowthTab = lazy(() =>
  TAB_MODULES.growth().then((module) => ({ default: module.GrowthTab }))
)
const ActivityTab = lazy(() =>
  TAB_MODULES.activity().then((module) => ({ default: module.ActivityTab }))
)
const ExperienceTab = lazy(() =>
  TAB_MODULES.experience().then((module) => ({
    default: module.ExperienceTab,
  }))
)
const ChannelsTab = lazy(() =>
  TAB_MODULES.channels().then((module) => ({ default: module.ChannelsTab }))
)
const RiskTab = lazy(() =>
  TAB_MODULES.risk().then((module) => ({ default: module.RiskTab }))
)
const PersonasTab = lazy(() =>
  TAB_MODULES.personas().then((module) => ({ default: module.PersonasTab }))
)

/** How long a tab opened at a panel waits for that panel to be drawn. */
const SECTION_WAIT_MS = 6000

/** What a tab shows while its code loads: the verdict's place and a panel's. */
function TabFallback() {
  return (
    <div className='grid gap-4'>
      <Skeleton className='h-11 w-full rounded-xl' />
      <Skeleton className='h-40 w-full rounded-xl' />
    </div>
  )
}

// The capacity view carries live in-flight counts; the pool is all live.
// The pool tab itself refreshes at the interval chosen on it.
const REFRESH_MS: Partial<Record<InsightsView, number>> = {
  capacity: 30_000,
  pool: 15_000,
}

// The previous period has ended, so its figures change only when the range
// moves; they are kept longer than the current period's.
const PREVIOUS_STALE_MS = 5 * 60_000

/** The range toggle's value for the 1-day preset read as the last 24 hours. */
const LAST_24_HOURS = '24h'

function tabMaxDays(tab: InsightsTab) {
  if (tab !== 'overview') return VIEW_MAX_DAYS[tab]
  return Math.min(
    ...OVERVIEW_VIEWS.filter((view) => view !== 'pool').map(
      (view) => VIEW_MAX_DAYS[view]
    )
  )
}

/**
 * The root-only site dashboard. Each tab reads one /api/site-insights view
 * over the chosen number of days, clamped to what that view accepts, and the
 * same view over the period before it for comparison. The overview reads
 * several views and lists what needs attention.
 */
export function SiteInsights() {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const tab: InsightsTab = search.tab ?? 'overview'
  const days = Math.min(search.days ?? 7, tabMaxDays(tab))
  // The 1-day preset reads today, or the last 24 hours when rolling.
  const rolling = search.rolling === true
  // The end is fixed at load, so cached results do not refetch on every
  // render and a refetch re-reads the same window; only Refresh moves it to
  // now. Changing the range keeps it.
  const [now, setNow] = useState(() => Math.floor(Date.now() / 1000))
  // The clock the page compares its end with, to say when the figures are
  // from; it does not move the end.
  const [clock, setClock] = useState(() => Math.floor(Date.now() / 1000))
  useEffect(() => {
    const timer = setInterval(
      () => setClock(Math.floor(Date.now() / 1000)),
      30_000
    )
    return () => clearInterval(timer)
  }, [])
  const behind = clock - now > STALE_VIEW_SECONDS
  const [poolRefresh, setPoolRefresh] = useState(readPoolRefresh)
  // A range of days starts on the hour it starts in, so a span is the same on
  // every tab; today starts at the viewer's midnight.
  const range: InsightsRangeInfo = {
    start: rangeStart(now, days, rolling),
    end: now,
    days,
    hourly: days <= HOURLY_MAX_DAYS,
  }
  // A finding may open a tab at one of its panels. The panel is drawn only
  // once the tab's code and data arrive, so the jump waits for it.
  const [jump, setJump] = useState<{ tab: InsightsTab; section: string }>()
  const openTab = (next: InsightsTab, section?: string) => {
    setJump(section ? { tab: next, section } : undefined)
    void navigate({ search: (prev) => ({ ...prev, tab: next }) })
  }
  useEffect(() => {
    if (!jump || jump.tab !== tab) return
    const started = Date.now()
    const timer = setInterval(() => {
      const panel = document.querySelector(`#${jump.section}`)
      if (panel) {
        revealPanel(panel)
        panel.scrollIntoView({ block: 'start' })
      }
      if (panel || Date.now() - started > SECTION_WAIT_MS) {
        clearInterval(timer)
        setJump(undefined)
      }
    }, 150)
    return () => clearInterval(timer)
  }, [jump, tab])

  const queryClient = useQueryClient()
  const viewDays = (view: InsightsView) =>
    Math.min(search.days ?? 7, VIEW_MAX_DAYS[view])
  const viewStart = (view: InsightsView) =>
    rangeStart(now, viewDays(view), rolling)
  // Only the quality view takes the model filter. The overview reads it
  // unfiltered, so its figures do not follow a filter set on another tab.
  const models = search.models ?? []
  const filterOf = (view: InsightsView, filtered: boolean) =>
    view === 'quality' && filtered ? models : []
  // The capacity tab can narrow to one provider; the overview never does.
  const vendorOf = (view: InsightsView, filtered: boolean) =>
    view === 'capacity' && filtered ? search.vendor : undefined
  const insightsQuery = (view: InsightsView, filtered = true) => {
    const range = {
      start_time: viewStart(view),
      end_time: now,
    }
    const only = filterOf(view, filtered)
    const vendor = vendorOf(view, filtered)
    return {
      queryKey: [
        'site-insights',
        view,
        range,
        ...(only.length ? [only] : []),
        ...(vendor ? [vendor] : []),
      ],
      queryFn: () => getInsights(view, range, only, vendor),
      // A tab prefetched on hover is still fresh when it opens.
      staleTime: 30_000,
    }
  }
  const previousQuery = (view: InsightsView, filtered = true) => {
    const range = previousRange({
      start: viewStart(view),
      end: now,
      days: viewDays(view),
    })
    const only = filterOf(view, filtered)
    const vendor = vendorOf(view, filtered)
    return {
      queryKey: [
        'site-insights',
        view,
        'previous',
        range,
        ...(only.length ? [only] : []),
        ...(vendor ? [vendor] : []),
      ],
      queryFn: () => getInsights(view, range, only, vendor),
      staleTime: PREVIOUS_STALE_MS,
      // The tab names a failed comparison where its changes would be.
      meta: { errorToast: false },
    }
  }
  const view = tab === 'overview' ? undefined : tab
  const query = useQuery({
    ...insightsQuery(view ?? 'capacity'),
    enabled: view !== undefined,
    refetchInterval:
      view === 'pool'
        ? poolRefresh * 1000 || false
        : ((view && REFRESH_MS[view]) ?? false),
    // A new range keeps the old figures on screen until its own arrive. Only
    // the same tab's data fits its component, so another tab starts empty.
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === view ? previous : undefined,
  })
  // The pool tab's use on both sides moves slowly; the server shares a
  // read for a minute.
  const provider: PoolProvider = search.provider ?? 'claude'
  const usage = useQuery({
    queryKey: ['site-insights', 'pool-usage', provider],
    queryFn: () => getPoolUsage(provider),
    enabled: tab === 'pool',
    refetchInterval: poolRefresh ? 60_000 : false,
    staleTime: 30_000,
  })
  // The Claude pool's quota ahead moves with the pool, so it refreshes with
  // it. Its failure is shown in its own panel, not as a toast on every poll.
  // The capacity tab and the overview read the same query for their verdicts,
  // which fall back to their own wording without it.
  const outlook = useQuery({
    queryKey: ['site-insights', 'pool-outlook'],
    queryFn: getPoolOutlook,
    enabled:
      (tab === 'pool' && provider === 'claude') ||
      tab === 'capacity' ||
      tab === 'overview',
    refetchInterval:
      tab === 'pool'
        ? poolRefresh * 1000 || false
        : (REFRESH_MS.capacity ?? false),
    meta: { errorToast: false },
  })
  // How long each upstream account's balance lasts. Balances are live and the
  // window ends now, so it takes no range; the overview reads it for its signal.
  // Its failure is named in its own panel, not as a toast.
  const runway = useQuery({
    queryKey: ['site-insights', 'upstream-runway'],
    queryFn: getUpstreamRunway,
    enabled: tab === 'upstream' || tab === 'overview',
    staleTime: 60_000,
    meta: { errorToast: false },
  })
  // How a typical day's requests spread over its hours, to project the days
  // a range covers in part. It moves slowly; a server without it only marks
  // those days.
  const dayProfile = useQuery({
    queryKey: ['site-insights', 'day-profile'],
    queryFn: getDayProfile,
    staleTime: 60 * 60_000,
    retry: false,
    meta: { errorToast: false },
  })
  // The finance, growth and quality tabs each show part of the business
  // view, which has no tab of its own. Its failure is named in the panels
  // that read it, not as a toast.
  const readsBusiness =
    tab === 'finance' || tab === 'growth' || tab === 'quality'
  const business = useQuery({
    ...insightsQuery('business'),
    enabled: readsBusiness,
    meta: { errorToast: false },
  })
  const businessPrevious = useQuery({
    ...previousQuery('business'),
    enabled: tab === 'growth' || tab === 'finance',
  })
  // The quality tab's model-behavior panel. An older server answers 404: the
  // panel names it in itself, and nothing is toasted.
  const behavior = useQuery({
    ...insightsQuery('model-behavior', false),
    enabled: tab === 'quality',
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === 'model-behavior' ? previous : undefined,
    meta: { errorToast: false },
  })
  // The activity tab's keys panel. A server without the view answers 404: the
  // panel is left out, and nothing is toasted.
  const keys = useQuery({
    ...insightsQuery('keys'),
    enabled: tab === 'activity',
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === 'keys' ? previous : undefined,
    meta: { errorToast: false },
  })
  // The activity tab's customers block. Like the keys panel, a server without
  // the view leaves it out.
  const customers = useQuery({
    ...insightsQuery('customers'),
    enabled: tab === 'activity',
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === 'customers' ? previous : undefined,
    meta: { errorToast: false },
  })
  // The channels tab's campaign payback and the risk tab's gate effect: each has
  // its own read, so the tab's other panels never wait on it. A server without
  // the view leaves the panel to say so.
  const campaigns = useQuery({
    ...insightsQuery('campaigns'),
    enabled: tab === 'channels',
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === 'campaigns' ? previous : undefined,
    meta: { errorToast: false },
  })
  const gate = useQuery({
    ...insightsQuery('gate'),
    enabled: tab === 'risk',
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === 'gate' ? previous : undefined,
    meta: { errorToast: false },
  })
  // The overview's own queries, so Refresh shows them loading there too.
  const overviewFetching = useIsFetching({ queryKey: ['site-insights'] })
  // The overview has no query of its own to say where the logs begin: the
  // capacity view's is the same query it already reads, so this shares it.
  const overviewLogs = useQuery({
    ...insightsQuery('capacity', false),
    enabled: tab === 'overview',
  })
  // Where the logs begin, from whichever view the page shows. The overview's
  // views reach back furthest, so its note starts from the earliest of them.
  const logsSince = (view === undefined ? overviewLogs.data : query.data) as
    | LogsSince
    | undefined
  const pageStart =
    view === undefined
      ? Math.min(
          ...OVERVIEW_VIEWS.filter((item) => item !== 'pool').map(viewStart)
        )
      : range.start
  // The pool is live and has no earlier period.
  const previous = useQuery({
    ...previousQuery(view ?? 'capacity'),
    enabled: view !== undefined && view !== 'pool' && view !== 'personas',
  })
  const prefetch = (next: InsightsTab) => {
    if (next === tab) return
    // The tab's code, so it is there by the click.
    void TAB_MODULES[next]()
    if (next === 'overview') return
    void queryClient.prefetchQuery(insightsQuery(next))
    if (next !== 'pool' && next !== 'personas') {
      void queryClient.prefetchQuery(previousQuery(next))
    }
    if (next === 'channels' || next === 'risk') {
      void queryClient.prefetchQuery({
        ...insightsQuery(next === 'channels' ? 'campaigns' : 'gate'),
        meta: { errorToast: false },
      })
    }
    if (next === 'activity') {
      void queryClient.prefetchQuery({
        ...insightsQuery('customers'),
        meta: { errorToast: false },
      })
      void queryClient.prefetchQuery({
        ...insightsQuery('keys'),
        meta: { errorToast: false },
      })
    }
  }

  const tabLabels: Record<InsightsTab, string> = {
    overview: t('Overview'),
    capacity: t('Capacity'),
    pool: t('Account pool'),
    quality: t('Service quality'),
    finance: t('Funds'),
    growth: t('Growth'),
    channels: t('Promotion channels'),
    upstream: t('Upstreams'),
    activity: t('Activity & retention'),
    experience: t('Customer experience'),
    personas: t('Customer personas'),
    risk: t('Risk'),
  }
  const groupLabels: Record<string, string> = {
    operations: t('Operations'),
    business: t('Revenue & growth'),
  }
  const presetLabel = (preset: number) =>
    preset === TODAY_DAYS ? t('Today') : t('{{count}} days', { count: preset })
  const refreshLabel = (seconds: number) => {
    if (seconds === 0) return t('Off')
    if (seconds < 60) return t('Every {{count}} seconds', { count: seconds })
    return t('Every {{count}} minutes', { count: seconds / 60 })
  }
  const refreshItems = POOL_REFRESH_CHOICES.map((seconds) => ({
    value: String(seconds),
    label: refreshLabel(seconds),
  }))
  const fetching = view ? query.isFetching : overviewFetching > 0
  // The pool is live and refreshes itself: its figures are from its last read.
  const asOf = tab === 'pool' ? Math.floor(query.dataUpdatedAt / 1000) : now
  const readsBusinessPrevious = tab === 'growth' || tab === 'finance'
  const sources: InsightsSources = {
    view: sourceState(query),
    previous: sourceState(previous),
    ...(readsBusiness && { business: sourceState(business) }),
    ...(readsBusinessPrevious && {
      businessPrevious: sourceState(businessPrevious),
    }),
    ...(tab === 'quality' && { behavior: sourceState(behavior) }),
    ...(tab === 'activity' && {
      keys: sourceState(keys),
      customers: sourceState(customers),
    }),
    ...(tab === 'channels' && { campaigns: sourceState(campaigns) }),
    ...(tab === 'risk' && { gate: sourceState(gate) }),
  }

  // On a narrow screen the tabs scroll sideways in one row; the open one is
  // kept in view, including when the page opens on a later tab.
  const tabsRef = useRef<HTMLDivElement>(null)
  // The open tab's content, which the section menu lists the panels of.
  const contentRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const list = tabsRef.current
    const active = list?.querySelector('[data-active]')
    if (!list || !active) return
    const box = list.getBoundingClientRect()
    const item = active.getBoundingClientRect()
    if (item.left < box.left) {
      list.scrollLeft -= box.left - item.left + 24
    } else if (item.right > box.right) {
      list.scrollLeft += item.right - box.right + 24
    }
  }, [tab])

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>
        <span className='inline-flex min-w-0 items-center gap-2'>
          <span className='truncate'>{t('Site Insights')}</span>
          <Badge variant='outline' className='shrink-0'>
            Root
          </Badge>
        </span>
      </SectionPageLayout.Title>
      <SectionPageLayout.Content>
        {/* A minmax track, so the tab row's width cannot widen the page. */}
        <div className='grid grid-cols-[minmax(0,1fr)] gap-4'>
          {/* Pinned to the top of the scrolling content, so a tab is one click
              away at any depth. The negative top and margins cover the content's
              padding, so nothing shows above or beside it. */}
          <div className='bg-background sticky -top-1 z-20 -mx-3 -mt-1 flex flex-wrap items-center justify-between gap-2 px-3 py-1 sm:-top-1.5 sm:-mx-4 sm:-mt-1.5 sm:px-4 sm:py-1.5'>
            <Tabs
              className='max-w-full min-w-0'
              value={tab}
              onValueChange={(value) =>
                navigate({
                  search: (prev) => ({ ...prev, tab: value as InsightsTab }),
                })
              }
            >
              <TabsList
                ref={tabsRef}
                className='no-scrollbar h-auto max-w-full justify-start overflow-x-auto group-data-horizontal/tabs:h-auto'
              >
                {INSIGHTS_TAB_GROUPS.map((group, index) => (
                  <Fragment key={group.key}>
                    {index > 0 && (
                      <span
                        aria-hidden
                        className='bg-border mx-1 h-4 w-px shrink-0'
                      />
                    )}
                    {group.key in groupLabels && (
                      <span
                        aria-hidden
                        className='text-muted-foreground shrink-0 px-1 text-[11px] whitespace-nowrap'
                      >
                        {groupLabels[group.key]}
                      </span>
                    )}
                    {group.tabs.map((item) => (
                      <TabsTrigger
                        key={item}
                        value={item}
                        className='h-7 flex-none px-2'
                        onPointerEnter={() => prefetch(item)}
                        onFocus={() => prefetch(item)}
                      >
                        {tabLabels[item]}
                      </TabsTrigger>
                    ))}
                  </Fragment>
                ))}
              </TabsList>
            </Tabs>
            <div className='flex items-center gap-2'>
              {tab === 'pool' ? (
                <Select
                  items={refreshItems}
                  value={String(poolRefresh)}
                  onValueChange={(value) => {
                    if (value === null) return
                    const next = Number(value)
                    setPoolRefresh(next)
                    writePoolRefresh(next)
                  }}
                >
                  <SelectTrigger className='h-8' aria-label={t('Auto refresh')}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      {refreshItems.map((item) => (
                        <SelectItem key={item.value} value={item.value}>
                          {item.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              ) : (
                <ToggleGroup
                  variant='outline'
                  size='sm'
                  value={[
                    rolling && days === TODAY_DAYS
                      ? LAST_24_HOURS
                      : String(days),
                  ]}
                  onValueChange={(value: string[]) => {
                    const next = value.at(-1)
                    if (next === LAST_24_HOURS) {
                      navigate({
                        search: (prev) => ({
                          ...prev,
                          days: TODAY_DAYS,
                          rolling: true,
                        }),
                      })
                    } else if (Number(next)) {
                      navigate({
                        search: (prev) => ({
                          ...prev,
                          days: Number(next),
                          rolling: undefined,
                        }),
                      })
                    }
                  }}
                >
                  <ToggleGroupItem value={LAST_24_HOURS}>
                    {t('Last 24 hours')}
                  </ToggleGroupItem>
                  {INSIGHTS_PRESETS.filter(
                    (preset) => preset <= tabMaxDays(tab)
                  ).map((preset) => (
                    <ToggleGroupItem key={preset} value={String(preset)}>
                      {presetLabel(preset)}
                    </ToggleGroupItem>
                  ))}
                </ToggleGroup>
              )}
              {asOf > 0 && (
                <span className='text-muted-foreground text-xs whitespace-nowrap tabular-nums'>
                  {t('As of {{time}}', { time: fmt.clock(asOf) })}
                </span>
              )}
              <SectionMenu container={contentRef} />
              <Button
                variant='outline'
                size='icon-sm'
                aria-label={t('Refresh')}
                onClick={() => setNow(Math.floor(Date.now() / 1000))}
                disabled={fetching}
              >
                <RefreshCw className={fetching ? 'animate-spin' : undefined} />
              </Button>
            </div>
          </div>
          {behind && tab !== 'pool' && (
            <p className='text-muted-foreground text-xs'>
              {t('Figures are from then; Refresh reads to now.')}
            </p>
          )}
          <LogsNote start={pageStart} logsSince={logsSince?.logs_since} />
          {view && query.isError && (
            <p className='text-destructive text-sm'>
              {query.error instanceof Error
                ? query.error.message
                : t('Failed to load site insights')}
            </p>
          )}
          <InsightsSpanContext.Provider
            value={{
              now,
              start: viewStart,
              hours: dayProfile.data?.hours ?? [],
            }}
          >
            <div ref={contentRef} className='grid grid-cols-[minmax(0,1fr)]'>
              <Suspense fallback={<TabFallback />}>
                {view ? (
                  <InsightsView
                    view={view}
                    data={query.data}
                    previous={previous.data}
                    sources={sources}
                    range={range}
                    onOpen={openTab}
                    business={{
                      data: business.data,
                      previous: businessPrevious.data,
                    }}
                    keys={keys.data}
                    customers={customers.data}
                    behavior={behavior.data}
                    campaigns={campaigns.data}
                    gate={gate.data}
                    models={{
                      selected: models,
                      onChange: (next) =>
                        navigate({
                          search: (prev) => ({
                            ...prev,
                            models: next.length > 0 ? next : undefined,
                          }),
                        }),
                    }}
                    pool={{
                      provider,
                      onProvider: (next) =>
                        navigate({
                          search: (prev) => ({ ...prev, provider: next }),
                        }),
                      usage: usage.data,
                      usageError:
                        usage.error instanceof Error
                          ? usage.error.message
                          : undefined,
                      outlook: outlook.data,
                      outlookError:
                        outlook.error instanceof Error
                          ? outlook.error.message
                          : undefined,
                    }}
                    capacity={{
                      vendor: search.vendor ?? 'all',
                      onVendor: (next) =>
                        navigate({
                          search: (prev) => ({
                            ...prev,
                            vendor: next === 'all' ? undefined : next,
                          }),
                        }),
                      outlook: outlook.data,
                    }}
                    runway={{
                      data: runway.data,
                      source: {
                        status: runway.status,
                        error:
                          runway.error instanceof Error
                            ? runway.error.message
                            : undefined,
                      },
                    }}
                  />
                ) : (
                  <OverviewTab
                    current={(next) => insightsQuery(next, false)}
                    previous={(next) => previousQuery(next, false)}
                    refreshMs={REFRESH_MS}
                    onOpen={openTab}
                    range={range}
                    outlook={outlook.data}
                    runway={runway.data}
                  />
                )}
              </Suspense>
            </div>
          </InsightsSpanContext.Provider>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

function InsightsView(props: {
  view: Exclude<
    InsightsView,
    'business' | 'keys' | 'customers' | 'model-behavior' | 'campaigns' | 'gate'
  >
  data: unknown
  previous: unknown
  sources: InsightsSources
  range: InsightsRangeInfo
  onOpen: (tab: InsightsTab, section?: string) => void
  business: { data: unknown; previous: unknown }
  keys: unknown
  customers: unknown
  behavior: unknown
  campaigns: unknown
  gate: unknown
  models: { selected: string[]; onChange: (models: string[]) => void }
  pool: {
    provider: PoolProvider
    onProvider: (provider: PoolProvider) => void
    usage: PoolUsage | undefined
    usageError: string | undefined
    outlook: EngineOutlook | undefined
    outlookError: string | undefined
  }
  capacity: {
    vendor: CapacityVendor
    onVendor: (vendor: CapacityVendor) => void
    outlook: EngineOutlook | undefined
  }
  runway: { data: UpstreamRunway | undefined; source: SourceState }
}) {
  // Each query key includes the view, so data always matches it. The
  // previous period's key does too, and is undefined until it loads.
  const previous = props.previous as never
  const range = props.range
  const onOpen = props.onOpen
  // Every tab but the pool gets its queries' states. A spread, so a tab that
  // does not declare sources yet still type-checks.
  const states = { sources: props.sources }
  switch (props.view) {
    case 'capacity':
      return (
        <CapacityTab
          data={props.data as never}
          previous={previous}
          vendor={props.capacity.vendor}
          onVendor={props.capacity.onVendor}
          range={range}
          onOpen={onOpen}
          outlook={props.capacity.outlook}
          {...states}
        />
      )
    case 'finance':
      return (
        <FinanceTab
          data={props.data as never}
          previous={previous}
          business={props.business.data as never}
          businessPrevious={props.business.previous as never}
          range={range}
          onOpen={onOpen}
          {...states}
        />
      )
    case 'personas':
      return <PersonasTab data={props.data as never} />
    case 'risk':
      return (
        <RiskTab
          data={props.data as never}
          previous={previous}
          gate={props.gate as never}
          range={range}
          onOpen={onOpen}
          {...states}
        />
      )
    case 'growth':
      return (
        <GrowthTab
          data={props.data as never}
          previous={previous}
          business={props.business.data as never}
          businessPrevious={props.business.previous as never}
          range={range}
          onOpen={onOpen}
          {...states}
        />
      )
    case 'activity':
      return (
        <ActivityTab
          data={props.data as never}
          previous={previous}
          keys={props.keys as never}
          customers={props.customers as never}
          range={range}
          onOpen={onOpen}
          {...states}
        />
      )
    case 'experience':
      return (
        <ExperienceTab
          data={props.data as never}
          previous={previous}
          range={range}
          onOpen={onOpen}
          {...states}
        />
      )
    case 'quality':
      return (
        <QualityTab
          data={props.data as never}
          previous={previous}
          models={props.models}
          business={props.business.data as never}
          behavior={props.behavior as never}
          range={range}
          onOpen={onOpen}
          {...states}
        />
      )
    case 'pool':
      return <PoolTab data={props.data as never} {...props.pool} />
    case 'channels':
      return (
        <ChannelsTab
          data={props.data as never}
          previous={previous}
          campaigns={props.campaigns as never}
          range={range}
          onOpen={onOpen}
          {...states}
        />
      )
    case 'upstream':
      return (
        <UpstreamTab
          data={props.data as never}
          previous={previous}
          range={range}
          onOpen={onOpen}
          runway={props.runway.data}
          runwaySource={props.runway.source}
          {...states}
        />
      )
  }
}
