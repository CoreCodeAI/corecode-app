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
import { useNavigate, useSearch } from '@tanstack/react-router'
import { CircleAlert, RefreshCw } from 'lucide-react'
import { useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatTimestampRelative } from '@/lib/format'

import { PELICAN_QUERY_KEY, getPelicanData } from './api'
import { GroupSection } from './components/group-section'
import { RunDialog } from './components/run-dialog'
import { PELICAN_CARD_STYLE, PELICAN_LATEST_RUNS } from './lib/format'
import type { PelicanGroup, PelicanRun } from './types'

const ALL_GROUPS = 'all'

export function Pelican() {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const search = useSearch({ from: '/_authenticated/pelican/' })
  const navigate = useNavigate()
  const [selected, setSelected] = useState<{
    group: PelicanGroup
    run: PelicanRun
  } | null>(null)

  const dataQuery = useQuery({
    queryKey: PELICAN_QUERY_KEY,
    queryFn: getPelicanData,
    refetchInterval: 5 * 60_000,
  })
  const data = dataQuery.data
  const groups = useMemo(() => data?.groups ?? [], [data])
  const active = groups.some((group) => group.slug === search.group)
    ? (search.group ?? ALL_GROUPS)
    : ALL_GROUPS
  const shownGroups =
    active === ALL_GROUPS
      ? groups
      : groups.filter((group) => group.slug === active)
  const totalShown = groups.reduce(
    (sum, group) => sum + Math.min(group.runs.length, PELICAN_LATEST_RUNS),
    0
  )
  const updated = data?.updated ?? 0

  const handleGroupChange = (next: string) => {
    void navigate({
      to: '/pelican',
      search: (prev) => ({
        ...prev,
        group: next === ALL_GROUPS ? undefined : next,
      }),
      replace: true,
    })
  }

  let body: ReactNode
  if (dataQuery.isPending) {
    body = (
      <div className='flex gap-4 overflow-hidden'>
        {Array.from({ length: 4 }, (_, index) => (
          <Skeleton
            key={index}
            className='aspect-[4/3] shrink-0 rounded-xl'
            style={PELICAN_CARD_STYLE}
          />
        ))}
      </div>
    )
  } else if (dataQuery.isError) {
    body = (
      <Card>
        <CardContent className='flex flex-col items-center gap-3 py-10 text-center'>
          <CircleAlert className='text-destructive size-6' aria-hidden />
          <p className='text-sm'>{dataQuery.error.message}</p>
          <Button
            variant='outline'
            size='sm'
            onClick={() => void dataQuery.refetch()}
            disabled={dataQuery.isFetching}
          >
            <RefreshCw className='size-4' aria-hidden />
            {t('Refresh')}
          </Button>
        </CardContent>
      </Card>
    )
  } else if (groups.length === 0) {
    body = (
      <Card>
        <CardContent className='text-muted-foreground py-10 text-center text-sm'>
          {t(
            'No runs yet. The first drawing appears after the next scheduled test.'
          )}
        </CardContent>
      </Card>
    )
  } else {
    body = (
      <div className='flex flex-col gap-10'>
        {shownGroups.map((group) => (
          <GroupSection
            key={group.slug}
            group={group}
            updated={updated}
            onSelect={(run) => setSelected({ group, run })}
          />
        ))}
      </div>
    )
  }

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>{t('Pelican Test')}</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <div className='flex items-center gap-2'>
            {updated > 0 && (
              <span className='text-muted-foreground text-xs'>
                {t('Updated {{time}}', {
                  time: formatTimestampRelative(updated, 'seconds', locale),
                })}
              </span>
            )}
            <Button
              variant='outline'
              size='sm'
              onClick={() => void dataQuery.refetch()}
              disabled={dataQuery.isFetching}
            >
              <RefreshCw className='size-4' aria-hidden />
              {t('Refresh')}
            </Button>
          </div>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='flex flex-col gap-6'>
            <div className='flex flex-col gap-2'>
              <p className='text-muted-foreground max-w-3xl text-sm'>
                {t(
                  "Each group's model draws the same prompt on a schedule, so you can compare models by looking at the artwork."
                )}
              </p>
              <p className='text-muted-foreground max-w-3xl text-xs leading-relaxed'>
                {t(
                  "The same model draws differently every time: a pelican may miss a leg or have wheels that don't turn. Look at several pieces before comparing."
                )}
              </p>
            </div>
            {groups.length === 0 ? null : (
              <div className='flex flex-wrap items-center justify-between gap-3'>
                <Tabs
                  value={active}
                  onValueChange={handleGroupChange as (value: string) => void}
                >
                  <TabsList>
                    <TabsTrigger value={ALL_GROUPS} className='gap-1.5'>
                      {t('All groups')}
                      <TabCount value={totalShown} locale={locale} />
                    </TabsTrigger>
                    {groups.map((group) => (
                      <TabsTrigger
                        key={group.slug}
                        value={group.slug}
                        className='gap-1.5'
                      >
                        {group.name}
                        <TabCount value={group.runs.length} locale={locale} />
                      </TabsTrigger>
                    ))}
                  </TabsList>
                </Tabs>
                <p className='text-muted-foreground text-xs'>
                  {t('Latest {{count}} per group', {
                    count: PELICAN_LATEST_RUNS,
                  })}
                </p>
              </div>
            )}
            {body}
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>
      {/* SectionPageLayout renders only its slot children, so the dialog sits beside it. */}
      <RunDialog
        open={selected !== null}
        onOpenChange={(open) => {
          if (!open) {
            setSelected(null)
          }
        }}
        slug={selected?.group.slug ?? ''}
        groupName={selected?.group.name ?? ''}
        model={selected?.run.model ?? selected?.group.model ?? ''}
        run={selected?.run ?? null}
      />
    </>
  )
}

function TabCount(props: { value: number; locale: Intl.LocalesArgument }) {
  return (
    <span className='bg-muted text-muted-foreground rounded-full px-1.5 text-[11px] tabular-nums'>
      {formatNumber(props.value, props.locale)}
    </span>
  )
}
