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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { describe, expect, it, vi } from 'vitest'

import {
  accountLimits,
  dailyPeaks,
  diagnoseRejections,
  enabledInFlight,
  engineRefusals,
  failureHours,
  headroom,
  peakTrend,
  periodSpan,
} from '../../capacity-analysis'
import type { CapacityHour, CapacityInsights, EngineGroup } from '../../types'
import { CapacityTab } from '../capacity-tab'
import { outlook } from './outlook-fixture'

vi.mock('@tanstack/react-router', () => ({
  Link: (props: { children: ReactNode }) => <a href='#'>{props.children}</a>,
}))

function group(overrides: Partial<EngineGroup>): EngineGroup {
  return {
    id: 1,
    name: 'group',
    channel: 'claude',
    enabled: true,
    in_flight: 0,
    effective_limit: 10,
    override_limit: null,
    accounts: 1,
    eligible: 1,
    slots: 5,
    counts: null,
    quota_budget: true,
    five_hour_budget: 90,
    seven_day_budget: 95,
    ...overrides,
  }
}

function insights(): CapacityInsights {
  return {
    requests: 10,
    errors: 0,
    peak_concurrency: 3,
    peak_at: 0,
    peak_rpm: 2,
    peak_rpm_at: 0,
    error_categories: [],
    hourly: [],
    user_peaks: [],
    truncated: false,
    in_flight: 7,
    in_flight_users: [],
    user_limits: [],
    limit_rejections: [],
    limit_rejection_total: 4,
    limit_rejected_users: [],
    concurrency_limits: null,
    concurrency_tiers: null,
    pool: {
      configured: true,
      observed_at_ms: 0,
      credential_concurrency: 5,
      five_hour_budget: 90,
      seven_day_budget: 95,
      eligible_accounts: 3,
      effective_slots: 30,
      in_flight: 0,
      groups: [
        group({
          id: 1,
          channel: 'claude',
          accounts: 4,
          slots: 20,
          in_flight: 5,
        }),
        group({
          id: 2,
          channel: 'codex',
          accounts: 1,
          slots: 10,
          in_flight: 2,
        }),
      ],
      accounts: [],
      five_hour_estimate: null,
      week_estimate: null,
      refills: [],
    },
  } as unknown as CapacityInsights
}

const client = new QueryClient()
const wrapper = (props: { children: ReactNode }) => (
  <QueryClientProvider client={client}>{props.children}</QueryClientProvider>
)

describe('capacity tab by provider', () => {
  it('offers every provider and reports which one was picked', async () => {
    const onVendor = vi.fn()
    render(<CapacityTab data={insights()} vendor='all' onVendor={onVendor} />, {
      wrapper,
    })
    expect(screen.getByText('All providers')).toBeTruthy()
    await userEvent.click(screen.getByText('Codex'))
    expect(onVendor).toHaveBeenCalledWith('codex')
  })

  it('shows per-user limits only across every provider', () => {
    const { rerender } = render(
      <CapacityTab data={insights()} vendor='all' />,
      { wrapper }
    )
    expect(screen.getByText('Per-user limit 429')).toBeTruthy()
    expect(screen.getByText('Peak concurrency by user')).toBeTruthy()
    expect(screen.getByText('30 pool slots')).toBeTruthy()

    rerender(<CapacityTab data={insights()} vendor='codex' />)
    expect(screen.queryByText('Per-user limit 429')).toBeNull()
    expect(screen.queryByText('Peak concurrency by user')).toBeNull()
    // Codex's own slots and in-flight count, from its engine groups.
    expect(screen.getByText('10 pool slots')).toBeTruthy()
    expect(screen.getAllByText('Upstream rate limit').length).toBeGreaterThan(0)
  })
})

const HOUR = 3600

function hour(at: number, values: Partial<CapacityHour> = {}): CapacityHour {
  return {
    hour: at,
    requests: 100,
    errors: 0,
    peak_concurrency: 0,
    engine_rejections: 0,
    upstream_rate_limits: 0,
    ...values,
  }
}

describe('capacity analysis', () => {
  it('counts closed hours near and past the slots, leaving out the open one', () => {
    const rows = [
      hour(0, { peak_concurrency: 9 }),
      hour(HOUR, { peak_concurrency: 5 }),
      hour(2 * HOUR, { peak_concurrency: 12 }),
    ]
    expect(headroom(rows, 10, 2 * HOUR + 60)).toEqual({
      near: 1,
      over: 0,
      tightest: { hour: 0, peak: 9, free: 1 },
    })
    expect(headroom(rows, 10, 3 * HOUR)).toEqual({
      near: 2,
      over: 1,
      tightest: { hour: 2 * HOUR, peak: 12, free: -2 },
    })
    expect(headroom(rows, 0, 3 * HOUR)).toBeUndefined()
  })

  it('weighs engine rejections by the peak of their hour', () => {
    const rows = [
      hour(0, { peak_concurrency: 9, engine_rejections: 9 }),
      hour(HOUR, { peak_concurrency: 2, engine_rejections: 15 }),
      hour(2 * HOUR, { peak_concurrency: 1 }),
    ]
    expect(diagnoseRejections(rows, 10)).toEqual({
      total: 24,
      hours: 2,
      worst: { hour: HOUR, count: 15, peak: 2 },
      saturated: 9,
      cause: 'eligibility',
    })
    expect(diagnoseRejections(rows, 0)?.cause).toBeUndefined()
    expect(diagnoseRejections(rows.slice(2), 10)).toBeUndefined()
    rows[0].engine_rejections = 15
    expect(diagnoseRejections(rows, 10)?.cause).toBe('saturation')
    // Under POOL_FULL_DANGER rejections a cause is not named.
    expect(
      diagnoseRejections(
        [hour(0, { peak_concurrency: 9, engine_rejections: 3 })],
        10
      )?.cause
    ).toBeUndefined()
  })

  it('flags no blip on a near-zero usual rate, and flags one real bad hour', () => {
    const day = 86400
    // Thirty hours at 0.1% and ten blips at 2%: the blips are the usual
    // rate's noise, not a bad hour, so none is flagged.
    const rows = Array.from({ length: 40 }, (_, index) =>
      hour(day + index * HOUR, {
        requests: 1000,
        errors: index % 4 === 0 ? 20 : 1,
      })
    )
    const steady = failureHours(rows, [], day, day + 40 * HOUR)
    expect(steady.filter((row) => row.spike)).toEqual([])
    expect(steady[0]).toMatchObject({ rate: 0.02, usual: 0.001, spike: false })
    // One hour at 10% of 1,000 requests is far past 2% and past 3× usual.
    rows[7] = hour(day + 7 * HOUR, { requests: 1000, errors: 100 })
    const bad = failureHours(rows, [], day, day + 40 * HOUR)
    expect(bad.filter((row) => row.spike).map((row) => row.hour)).toEqual([
      day + 7 * HOUR,
    ])
  })

  it('flags the hours a service outage hit, not hours of refusals the service could not serve', () => {
    const day = 86400
    // Thirty quiet hours, ten hours where no-channel refusals were most of the
    // failures (the production shape), and one hour with a real upstream outage.
    const rows = Array.from({ length: 41 }, (_, index) => {
      const at = day + index * HOUR
      if (index === 40) {
        return hour(at, {
          requests: 1000,
          errors: 150,
          service_requests: 1000,
          service_errors: 150,
        })
      }
      if (index >= 30) {
        return hour(at, {
          requests: 300,
          errors: 60,
          service_requests: 245,
          service_errors: 5,
        })
      }
      return hour(at, {
        requests: 1000,
        errors: 2,
        service_requests: 1000,
        service_errors: 2,
      })
    })
    const end = day + 41 * HOUR
    const flagged = (series: CapacityHour[]) =>
      failureHours(series, [], day, end)
        .filter((row) => row.spike)
        .map((row) => row.hour)
    expect(flagged(rows)).toEqual([day + 40 * HOUR])
    // Without the service's counts the same hours read as they did: each
    // refusal hour flags beside the outage.
    const unsplit = rows.map((row) => ({
      ...row,
      service_requests: undefined,
      service_errors: undefined,
    }))
    expect(flagged(unsplit)).toHaveLength(11)
    // One hour without the counts drops the whole series back to the logged ones.
    const mixed = rows.map((row, index) =>
      index === 0
        ? { ...row, service_requests: undefined, service_errors: undefined }
        : row
    )
    expect(flagged(mixed)).toHaveLength(11)
  })

  it('does not flag a low-volume hour with a high rate', () => {
    const day = 86400
    const rows = [
      hour(day, { requests: 1000, errors: 1 }),
      // Half of 30 requests failed: a high rate on too few requests to judge.
      hour(day + HOUR, { requests: 30, errors: 15 }),
      // Every one of 20 requests failed: 20 failures, but under 100 requests.
      hour(day + 2 * HOUR, { requests: 20, errors: 20 }),
    ]
    const hours = failureHours(rows, [], day, day + 3 * HOUR + 60)
    expect(hours.map((row) => row.spike)).toEqual([false, false, false])
    expect(hours.map((row) => row.rate)).toEqual([0.001, 0.5, 1])
  })

  it('takes the peak of whole days only', () => {
    const day = 86400
    const rows = Array.from({ length: 50 }, (_, index) =>
      hour(index * HOUR + 12 * HOUR, { peak_concurrency: index })
    )
    // Hours 12..61: the first and last days are cut.
    expect(dailyPeaks(rows, 100 * day, (at) => Math.floor(at / day))).toEqual([
      { day: 1, peak: 35 },
    ])
  })

  it('fits the daily peak and counts the days until it meets the slots', () => {
    expect(peakTrend([10, 12, 14, 16, 18], 30)).toEqual({
      slope: 2,
      fitted: 18,
      daysToFull: 6,
    })
    expect(peakTrend([10, 12, 14, 16, 18], 0)).toEqual({
      slope: 2,
      fitted: 18,
    })
    expect(peakTrend([18, 16, 14, 12, 10], 30)?.daysToFull).toBeUndefined()
    expect(peakTrend([40, 40, 40, 41, 42], 30)?.daysToFull).toBe(0)
    expect(peakTrend([10, 12, 14, 16], 30)).toBeUndefined()
  })

  it('finds the previous period by the range, or by the series', () => {
    const range = { start: 100, end: 86500, days: 1, hourly: true }
    expect(periodSpan(range, [], [])).toBe(86400)
    expect(periodSpan(undefined, [hour(7200)], [hour(3600)])).toBe(3600)
    expect(periodSpan(undefined, [hour(7200)], null)).toBeUndefined()
    // A range that starts mid-hour still spans whole days, so the previous
    // period lands on the same hours.
    expect(
      periodSpan({ start: 3700, end: 90000, days: 1, hourly: true }, [], [])
    ).toBe(86400)
  })
})

describe('capacity tab by range', () => {
  const now = 30 * 86400
  const day = { start: now - 86400, end: now, days: 1, hourly: true }
  const week = { start: now - 7 * 86400, end: now, days: 7, hourly: false }

  it('names the service failures and says they were steady when no hour stood out', () => {
    const data = insights()
    // Each hour: 60 failures, 55 of them no-channel refusals, so 5 of 945.
    data.hourly = Array.from({ length: 24 }, (_, index) =>
      hour(now - 24 * HOUR + index * HOUR, {
        requests: 1000,
        errors: 60,
        service_requests: 945,
        service_errors: 5,
      })
    )
    render(<CapacityTab data={data} vendor='all' range={day} />, { wrapper })
    expect(
      screen.getByText(
        'Service failures: requests no channel could take and the customers’ own errors left out. Failures were steady: no hour failed far above its usual rate.'
      )
    ).toBeTruthy()
  })

  it('drops the weekday grid under a week and diagnoses short-pool 429s', () => {
    const data = insights()
    data.hourly = [
      hour(now - 2 * HOUR, { peak_concurrency: 4, engine_rejections: 20 }),
      hour(now - HOUR + 600, { peak_concurrency: 1 }),
    ]
    render(<CapacityTab data={data} vendor='all' range={day} />, { wrapper })
    expect(
      screen.queryByText('Peak concurrency by weekday and hour')
    ).toBeNull()
    expect(screen.queryByText('Daily peak concurrency')).toBeNull()
    expect(screen.getByText('Hourly failure rate')).toBeTruthy()
    expect(
      screen.getByText(
        /with the peak only 4 of 30 slots: too few accounts were schedulable then/
      )
    ).toBeTruthy()
    expect(screen.getByText('Check the account pool')).toBeTruthy()
  })

  it('keeps the weekday grid from a week up, beside the daily peak trend', () => {
    const data = insights()
    data.hourly = Array.from({ length: 7 * 24 }, (_, index) =>
      hour(now - (7 * 24 - index) * HOUR, { peak_concurrency: 2 })
    )
    render(<CapacityTab data={data} vendor='all' range={week} />, { wrapper })
    expect(
      screen.getByText('Peak concurrency by weekday and hour')
    ).toBeTruthy()
    expect(screen.getByText('Daily peak concurrency')).toBeTruthy()
  })
})

describe('capacity on the pool’s own terms', () => {
  it('reads the pool’s peak against the slots where the server sends it', () => {
    const rows = [
      hour(0, { peak_concurrency: 14, pool_peak: 7, engine_rejections: 20 }),
      hour(HOUR, { peak_concurrency: 4 }),
    ]
    // The site's 14 is past the slots; the pool's 7 is under them.
    expect(headroom(rows, 10, 3 * HOUR)).toEqual({
      near: 0,
      over: 0,
      tightest: { hour: 0, peak: 7, free: 3 },
    })
    expect(diagnoseRejections(rows, 10)?.cause).toBe('eligibility')
    expect(dailyPeaks(rows, 100 * HOUR, () => 0)).toEqual([])
  })

  it('reads the site’s peak per day when the pool’s is not the headline', () => {
    const rows = Array.from({ length: 24 }, (_, index) =>
      hour(
        index * HOUR,
        index === 0 ? { peak_concurrency: 14, pool_peak: 7 } : {}
      )
    )
    expect(dailyPeaks(rows, 100 * HOUR, () => 0, false)).toEqual([
      { day: 0, peak: 14 },
    ])
    expect(dailyPeaks(rows, 100 * HOUR, () => 0)).toEqual([{ day: 0, peak: 7 }])
  })

  it('splits the engine’s refusals, counts enabled groups, and reads each group’s limit', () => {
    expect(
      engineRefusals([
        { name: 'engine_concurrency', count: 5 },
        { name: 'engine_limit', count: 2 },
        { name: 'engine_budget', count: 1 },
        { name: 'upstream_rate_limit', count: 9 },
      ])
    ).toEqual({ full: 5, limit: 2, budget: 1 })
    expect(engineRefusals(null)).toEqual({ full: 0, limit: 0, budget: 0 })
    const groups = [
      group({ id: 1, in_flight: 5 }),
      group({ id: 2, in_flight: 3, enabled: false }),
    ]
    expect(enabledInFlight(groups)).toBe(5)
    expect(accountLimits(groups, 4)).toEqual([4])
    expect(
      accountLimits(
        [
          { ...group({ id: 1 }), credential_limit: 8 },
          group({ id: 3 }),
          { ...group({ id: 2, enabled: false }), credential_limit: 2 },
        ],
        4
      )
    ).toEqual([4, 8])
    expect(
      accountLimits([{ ...group({ id: 5 }), credential_limit: 0 }], 4)
    ).toEqual([0])
  })

  it('shows the pool peak beside the site’s, and the engine’s in-flight count', () => {
    const data = insights()
    data.in_flight = 99
    data.pool_peak = 6
    data.pool_peak_at = 0
    data.peak_concurrency = 40
    data.error_categories = [{ name: 'upstream_rate_limit', count: 3 }]
    data.limit_rejected_users = [{ user_id: 3, username: 'eve', count: 4 }]
    render(<CapacityTab data={data} vendor='all' />, { wrapper })
    expect(screen.getByText('Pool peak concurrency')).toBeTruthy()
    expect(
      screen.getByText(
        /^Pool peak 6 at .+, 20% of the 30 pool slots; the site's, every channel, was 40\.$/
      )
    ).toBeTruthy()
    // The engine's 5 + 2 over enabled groups, not this server's 99.
    expect(screen.getByText('7')).toBeTruthy()
    expect(screen.queryByText('99')).toBeNull()
    // Every provider's 429s are not Claude's.
    expect(screen.queryByText('Claude upstream rate limit')).toBeNull()
    expect(screen.getAllByText('Upstream rate limit').length).toBeGreaterThan(0)
    expect(screen.getByText('Refused attempts')).toBeTruthy()
  })

  it('names no peak minute for a provider with no request', () => {
    const data = insights()
    data.requests = 0
    data.peak_rpm = 0
    data.peak_rpm_at = 0
    render(<CapacityTab data={data} vendor='all' />, { wrapper })
    expect(screen.getByText('0 failed')).toBeTruthy()
    expect(screen.queryByText(/peak 0\/min/)).toBeNull()
  })

  it('reads the site’s peak, not the pool’s, when a stale range sends no top-level pool peak', () => {
    const data = insights()
    data.peak_concurrency = 40
    data.hourly = [hour(0, { peak_concurrency: 40, pool_peak: 6 })]
    render(<CapacityTab data={data} vendor='all' />, { wrapper })
    expect(screen.queryByText('Pool peak concurrency')).toBeNull()
    expect(screen.getAllByText('Peak concurrency').length).toBeGreaterThan(0)
  })

  it('says the pool served nothing instead of printing a time for a zero peak', () => {
    const data = insights()
    data.pool_peak = 0
    data.pool_peak_at = 0
    data.peak_concurrency = 10
    render(<CapacityTab data={data} vendor='all' />, { wrapper })
    // Once as a line of the verdict, once under the chart's title.
    expect(
      screen.getAllByText(
        "No request was served through the pool in this range; the site's, every channel, was 10."
      )
    ).toHaveLength(2)
    expect(screen.queryByText(/^Pool peak 0 at/)).toBeNull()
    expect(
      screen.getByText('No request was served through the pool')
    ).toBeTruthy()
  })

  it('counts the stale-note hours of a whole-day range, not its partial hour', () => {
    const data = insights()
    data.stale_hours = 3
    const now = 30 * 86400 + 2400
    render(
      <CapacityTab
        data={data}
        vendor='all'
        range={{
          // 30 days back falls 40 minutes into an hour; the range starts on it.
          start: now - 30 * 86400 - 2400,
          end: now,
          days: 30,
          hourly: false,
        }}
      />,
      { wrapper }
    )
    expect(
      screen.getByText(/^3 of the range’s 721 hours are still counted/)
    ).toBeTruthy()
  })

  it('reads no data to compare when the previous period lies before the logs', () => {
    const now = 30 * 86400
    const range = { start: now - 86400, end: now, days: 1, hourly: true }
    const data = insights()
    data.logs_since = range.start + HOUR
    const previous = insights()
    previous.requests = 0
    render(
      <CapacityTab
        data={data}
        previous={previous}
        range={range}
        vendor='all'
      />,
      { wrapper }
    )
    expect(screen.getAllByText('No data to compare').length).toBeGreaterThan(0)
    expect(screen.queryByText('New this period')).toBeNull()
  })

  it('hides the in-flight meter when the pool cannot be read', () => {
    const data = insights()
    data.pool = { ...data.pool, error: 'engine down' }
    render(<CapacityTab data={data} vendor='all' />, { wrapper })
    expect(screen.getByText('The engine pool could not be read')).toBeTruthy()
    expect(screen.getByText('engine down')).toBeTruthy()
  })

  it('names the engine’s caps and budgets with their own actions', () => {
    const data = insights()
    data.error_categories = [
      { name: 'engine_limit', count: 3 },
      { name: 'engine_budget', count: 2 },
    ]
    render(<CapacityTab data={data} vendor='claude' />, { wrapper })
    expect(
      screen.getByText(
        /raise the group's limit or the key's cap\..*wait for the window to reset or add accounts\./
      )
    ).toBeTruthy()
    expect(
      screen.getByText('Also 3 at engine caps, 2 at account budgets')
    ).toBeTruthy()
  })

  it('says a failed read instead of printing none', () => {
    render(
      <CapacityTab
        data={undefined}
        vendor='all'
        sources={{
          view: { status: 'error', error: 'timeout' },
          previous: { status: 'error' },
        }}
      />,
      { wrapper }
    )
    expect(screen.getAllByText('timeout').length).toBeGreaterThan(0)
    expect(screen.queryByText('No failed requests in this range')).toBeNull()
    expect(screen.queryByText('No requests in this range')).toBeNull()
    expect(screen.getAllByText('Could not be read').length).toBeGreaterThan(0)
  })
})

describe('capacity tab first screen', () => {
  const now = 30 * 86400
  const week = { start: now - 7 * 86400, end: now, days: 7, hourly: false }
  const day = { start: now - 86400, end: now, days: 1, hourly: true }
  const weekOfHours = () =>
    Array.from({ length: 7 * 24 }, (_, index) =>
      hour(now - 7 * 86400 + index * HOUR, {
        requests: 100,
        errors: 2,
        peak_concurrency: 4,
      })
    )
  const titlesOf = () =>
    screen
      .getAllByRole('heading', { level: 3 })
      .map((heading) => heading.textContent)

  it('puts the supply gauge, daily requests and daily peak before the hourly chart on a week', () => {
    const data = insights()
    data.hourly = weekOfHours()
    render(
      <CapacityTab data={data} vendor='all' range={week} outlook={outlook()} />,
      { wrapper }
    )
    const titles = titlesOf()
    const first = titles.indexOf('Next 7 days: demand over supply')
    expect(first).toBeGreaterThanOrEqual(0)
    expect(titles.indexOf('Daily requests')).toBeGreaterThan(first)
    expect(titles.indexOf('Daily peak concurrency')).toBeGreaterThan(first)
    const hourlyAt = titles.indexOf('Hourly peak concurrency')
    expect(titles.indexOf('Daily peak concurrency')).toBeLessThan(hourlyAt)
    expect(titles.indexOf('Daily requests')).toBeLessThan(hourlyAt)
    expect(screen.getByTestId('supply-ratio')).toHaveTextContent('181')
  })

  it('leaves the gauge out of a view without the Claude outlook, and keeps the charts', () => {
    const data = insights()
    data.hourly = weekOfHours()
    render(
      <CapacityTab
        data={data}
        vendor='codex'
        range={week}
        outlook={outlook()}
      />,
      { wrapper }
    )
    expect(titlesOf()).not.toContain('Next 7 days: demand over supply')
    expect(titlesOf()).toContain('Daily requests')
  })

  it('keeps the hourly chart beside the gauge on a range under a week', () => {
    const data = insights()
    data.hourly = Array.from({ length: 24 }, (_, index) =>
      hour(now - 86400 + index * HOUR, { peak_concurrency: 4 })
    )
    render(
      <CapacityTab data={data} vendor='all' range={day} outlook={outlook()} />,
      { wrapper }
    )
    const titles = titlesOf()
    expect(titles.indexOf('Next 7 days: demand over supply')).toBeLessThan(
      titles.indexOf('Hourly peak concurrency')
    )
    expect(titles).not.toContain('Daily requests')
  })

  it('gives the per-user limit card a trend of its own', () => {
    const data = insights()
    data.hourly = weekOfHours()
    data.limit_rejections = [
      { at: now - 3 * HOUR, count: 5 },
      { at: now - 2 * HOUR, count: 9 },
    ]
    render(<CapacityTab data={data} vendor='all' range={week} />, { wrapper })
    const card = screen.getByText('Per-user limit 429').closest('div')
    const cell = card?.parentElement as HTMLElement
    expect(within(cell).getByText('4')).toBeInTheDocument()
    expect(cell.querySelector('svg')).toBeTruthy()
  })
})
