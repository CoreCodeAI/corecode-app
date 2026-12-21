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
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CircleHelp,
} from 'lucide-react'
import {
  Fragment,
  useState,
  type PointerEvent,
  type ReactElement,
  type ReactNode,
} from 'react'
import { useTranslation } from 'react-i18next'

import { TapTooltip, TapTooltipTrigger } from '@/components/tap-tooltip'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { TooltipContent, TooltipProvider } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

import { TONES, useInsightsFormat } from '../lib'
import type { PartialMark } from '../partial-days'
import type { NamedCount } from '../types'
import { metricLayout } from './metric-layout'

export function Panel(props: {
  title: ReactNode
  /** What the panel shows now, read from its figures: one sentence. */
  description?: ReactNode
  /** How the panel's figures are defined, shown from an icon by the title. */
  help?: string
  /** Why the panel's figures are missing, shown instead of the description. */
  error?: string
  actions?: ReactNode
  className?: string
  /** A name a link can jump to, as the overview's findings do. */
  id?: string
  children: ReactNode
}) {
  return (
    <Card
      id={props.id}
      data-card-hover='false'
      // The margin keeps a panel jumped to clear of the pinned tab row.
      className={cn('min-w-0 scroll-mt-14 gap-0 py-0', props.className)}
    >
      <div className='flex items-start justify-between gap-2 border-b px-4 py-3'>
        <div className='min-w-0'>
          <h3 className='flex items-center gap-1.5 text-sm font-semibold'>
            {props.title}
            {props.help && <HelpIcon help={props.help} title={props.title} />}
          </h3>
          {props.error ? (
            <p className='text-destructive mt-0.5 text-xs'>{props.error}</p>
          ) : (
            props.description != null && (
              <p className='text-muted-foreground mt-0.5 text-xs'>
                {props.description}
              </p>
            )
          )}
        </div>
        {props.actions}
      </div>
      <CardContent className='p-4'>{props.children}</CardContent>
    </Card>
  )
}

/**
 * A definition that opens on hover and on a click or tap. A click keeps it
 * open until the reader clicks elsewhere or presses Escape, so a long one can
 * be read, and a touch screen, which cannot hover, reaches it too.
 */
function HelpPopover(props: {
  trigger: ReactElement
  children: ReactNode
  title?: ReactNode
  help: string
}) {
  return (
    <Popover>
      <PopoverTrigger
        openOnHover
        delay={HELP_DELAY}
        closeDelay={HELP_CLOSE_DELAY}
        render={props.trigger}
      >
        {props.children}
      </PopoverTrigger>
      <PopoverContent
        side='top'
        className='w-auto max-w-xs gap-1 p-3 text-xs leading-relaxed font-normal'
      >
        {props.title != null && (
          <p className='text-foreground font-medium'>{props.title}</p>
        )}
        <p className='text-muted-foreground'>{props.help}</p>
      </PopoverContent>
    </Popover>
  )
}

/** A question-mark icon that explains how a panel's figures are counted. */
/**
 * A row of toggles that picks one provider, each with a count beside its
 * name, as the account pool and capacity tabs switch by.
 */
export function ProviderSwitch<K extends string>(props: {
  value: K
  items: { key: K; label: string; count?: number }[]
  onChange?: (value: K) => void
  ariaLabel: string
}) {
  return (
    <ToggleGroup
      variant='outline'
      size='sm'
      className='max-w-full justify-start overflow-x-auto'
      aria-label={props.ariaLabel}
      value={[props.value]}
      onValueChange={(value: string[]) => {
        const next = value.at(-1) as K | undefined
        if (next && next !== props.value) props.onChange?.(next)
      }}
    >
      {props.items.map((item) => (
        <ToggleGroupItem key={item.key} value={item.key}>
          {item.label}
          {item.count != null && (
            <span className='text-muted-foreground tabular-nums'>
              {item.count}
            </span>
          )}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  )
}

const VERDICT_TONES: Record<Tone, { bar: string; dot: string }> = {
  default: { bar: 'border-l-muted-foreground/40', dot: 'bg-muted-foreground' },
  good: { bar: 'border-l-emerald-500', dot: 'bg-emerald-500' },
  warning: { bar: 'border-l-amber-500', dot: 'bg-amber-500' },
  danger: { bar: 'border-l-destructive', dot: 'bg-destructive' },
}

/**
 * One figure of a verdict, small enough to sit in a row of them: the label,
 * the value, and the value's tone (a figure that is merely fine has none).
 */
export type VerdictChip = { label: string; value: string; tone?: Tone }

/**
 * A tab's answer, colored by how it reads: the first thing on the tab, so the
 * figures below it confirm rather than have to be read to find out. It is one
 * line, the headline, and a row of chips with the figures the answer rests on;
 * the rest of its sentences stay folded under "N details" until asked for, so
 * the charts below come into the first screen. Given text alone it is a
 * headline without details.
 */
export function Verdict(props: {
  tone: Tone
  text: string | undefined
  /** The answer's sentences in order; text alone is one headline. */
  points?: string[]
  /** The figures the answer rests on, drawn as a row under the headline. */
  chips?: VerdictChip[]
  loading?: boolean
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const tone = VERDICT_TONES[props.tone]
  if (props.loading) return <Skeleton className='h-11 w-full rounded-xl' />
  if (!props.text) return null
  const [headline, ...rest] = props.points?.length ? props.points : [props.text]
  const chips = props.chips ?? []
  const toggle = rest.length > 0 && (
    <CollapsibleTrigger
      render={<Button variant='ghost' size='xs' />}
      className='text-muted-foreground -mr-2 ml-auto shrink-0'
    >
      {open
        ? t('Hide details')
        : t('{{count}} details', { count: rest.length })}
      <ChevronDown
        aria-hidden
        className={cn('transition-transform', open && 'rotate-180')}
      />
    </CollapsibleTrigger>
  )
  return (
    <Collapsible
      open={open}
      onOpenChange={setOpen}
      role='status'
      className={cn(
        'bg-card rounded-xl border border-l-4 px-4 py-2.5 text-sm',
        tone.bar
      )}
    >
      <div className='flex items-start gap-2.5'>
        <span
          aria-hidden
          className={cn('mt-1.5 size-2 shrink-0 rounded-full', tone.dot)}
        />
        <div className='min-w-0 flex-1 leading-relaxed'>
          <div className='flex items-start gap-2'>
            {/* The trailing spaces keep the sentences apart when read as one text. */}
            <p className='font-medium'>{headline} </p>
            {chips.length === 0 && toggle}
          </div>
          {chips.length > 0 && (
            <div className='mt-1.5 flex flex-wrap items-center gap-1.5'>
              <ul
                role='list'
                className='contents'
                aria-label={t('Key figures')}
              >
                {chips.map((chip) => (
                  <li
                    key={chip.label}
                    className='bg-muted/50 inline-flex items-baseline gap-1.5 rounded-full border px-2.5 py-0.5 text-xs'
                  >
                    <span className='text-muted-foreground'>{chip.label}</span>
                    <span
                      className={cn(
                        'font-medium tabular-nums',
                        TONES[chip.tone ?? 'default']
                      )}
                    >
                      {chip.value}
                    </span>
                  </li>
                ))}
              </ul>
              {toggle}
            </div>
          )}
        </div>
      </div>
      {rest.length > 0 && (
        <CollapsibleContent keepMounted>
          <ul className='text-foreground/80 mt-2 grid list-disc gap-0.5 pl-9 text-[13px] leading-relaxed'>
            {rest.map((point) => (
              <li key={point}>{point} </li>
            ))}
          </ul>
        </CollapsibleContent>
      )}
    </Collapsible>
  )
}

export function HelpIcon(props: { help: string; title?: ReactNode }) {
  const { t } = useTranslation()
  return (
    <HelpPopover
      help={props.help}
      title={props.title}
      trigger={
        <button
          type='button'
          aria-label={t('How this is counted')}
          className='text-muted-foreground hover:text-foreground focus-visible:ring-ring/50 data-popup-open:text-foreground inline-flex cursor-help rounded-full outline-none focus-visible:ring-2'
        />
      }
    >
      <CircleHelp className='size-3.5' aria-hidden />
    </HelpPopover>
  )
}

/**
 * Status colors mean one thing each: danger needs action, warning needs a
 * look. A figure that is merely fine stays uncolored; good marks only a
 * change for the better.
 */
export type Tone = 'default' | 'warning' | 'danger' | 'good'

/**
 * A figure beside the same figure over the period before. Better says which
 * direction is an improvement; neutral figures are drawn without color.
 */
export type MetricDelta = {
  current: number
  previous: number | undefined
  better: 'up' | 'down' | 'neutral'
  /** Compare shares by percentage points instead of relative change. */
  points?: boolean
  /**
   * The previous period lies before the logs begin: it has no data, so
   * there is nothing to compare with, whatever its zeros say.
   */
  missing?: boolean
}

export type MetricItem = {
  label: string
  value: ReactNode
  /**
   * The figure's source is loading or failed: the card shows a muted -
   * instead of value, with no change, trend, meter or tone. Missing is not
   * zero.
   */
  missing?: boolean
  hint?: ReactNode
  tone?: Tone
  /** What the figure means, shown when the label is hovered or focused. */
  help?: string
  /** A share from 0 to 1, drawn as a bar under the value. */
  meter?: { value: number; tone?: Tone; label: string }
  delta?: MetricDelta
  /** A headline figure: wider, larger, with its trend drawn. */
  featured?: boolean
  /** The figure over the range, oldest first, drawn on a featured card. */
  trend?: TrendPoint[]
  /** How a trend point's value reads out; plain numbers by default. */
  trendFormat?: (value: number) => string
  /** Draws the trend as a bar per point, for amounts per hour or day. */
  trendBars?: boolean
}

const METER_TONES = {
  default: 'bg-primary/70',
  warning: 'bg-amber-500',
  danger: 'bg-destructive',
  good: 'bg-emerald-500',
}

/**
 * A horizontal bar for a share of a whole. An optional marker, such as a
 * quota budget, shades the track past it. Values are percentages.
 */
export function Meter(props: {
  value: number
  marker?: number
  tone?: Tone
  label: string
  className?: string
}) {
  const value = Math.min(100, Math.max(0, props.value))
  const marker = props.marker ?? 0
  return (
    <div
      role='meter'
      aria-label={props.label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(value)}
      className={cn(
        'bg-foreground/10 relative h-1.5 w-full overflow-hidden rounded-full',
        props.className
      )}
    >
      <div
        className={cn(
          'h-full rounded-full transition-[width] duration-500 ease-out',
          METER_TONES[props.tone ?? 'default']
        )}
        style={{ width: `${value}%` }}
      />
      {marker > 0 && marker < 100 && (
        <span
          aria-hidden
          className='border-foreground/60 bg-foreground/15 absolute inset-y-0 right-0 border-l-2'
          style={{ left: `${marker}%` }}
        />
      )}
    </div>
  )
}

const SORT_ICONS = { asc: ArrowUp, desc: ArrowDown } as const
const ARIA_SORT = { asc: 'ascending', desc: 'descending' } as const

/**
 * Sorts a table by its column. Kept beside the header's label, whose own
 * button opens the column's help.
 */
function SortButton(props: {
  label: string
  dir: 'asc' | 'desc' | undefined
  onClick: () => void
}) {
  const { t } = useTranslation()
  const Icon = props.dir ? SORT_ICONS[props.dir] : ArrowUpDown
  return (
    <button
      type='button'
      onClick={props.onClick}
      aria-label={t('Sort by {{column}}', { column: props.label })}
      className={cn(
        'hover:text-foreground focus-visible:ring-ring/50 -m-1 rounded-sm p-1 outline-none focus-visible:ring-2',
        !props.dir && 'text-muted-foreground/60'
      )}
    >
      <Icon className='size-3' aria-hidden />
    </button>
  )
}

/**
 * A label with a dotted underline that explains itself on hover, or on a
 * click or tap.
 */
export function HelpLabel(props: { label: ReactNode; help?: string }) {
  if (!props.help) return props.label
  return (
    <HelpPopover
      help={props.help}
      title={props.label}
      trigger={
        <button
          type='button'
          className='decoration-muted-foreground/50 hover:decoration-foreground data-popup-open:decoration-foreground focus-visible:ring-ring/50 cursor-help text-left underline decoration-dotted underline-offset-4 outline-none focus-visible:rounded-sm focus-visible:ring-2'
        />
      }
    >
      {props.label}
    </HelpPopover>
  )
}

/**
 * A bar or meter that reads out what it is made of on hover, keyboard focus
 * or a tap. The target is taller than the bar, so a finger finds it.
 */
export function ReadoutTip(props: {
  title: ReactNode
  rows: {
    key: string
    label: ReactNode
    value: ReactNode
    /** The color class of the mark the row stands for. */
    swatch?: string
  }[]
  children: ReactNode
}) {
  return (
    <TapTooltip>
      <TapTooltipTrigger
        render={
          <span
            tabIndex={0}
            className='focus-visible:ring-ring/50 -my-2 block cursor-default rounded-sm py-2 outline-none focus-visible:ring-2'
          />
        }
      >
        {props.children}
      </TapTooltipTrigger>
      <TooltipContent className='block min-w-48 py-2'>
        <p className='mb-1.5 font-semibold'>{props.title}</p>
        <dl className='grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 tabular-nums'>
          {props.rows.map((row) => (
            <Fragment key={row.key}>
              <dt className='flex items-center gap-1.5 opacity-80'>
                {row.swatch && (
                  <span
                    aria-hidden
                    className={cn('size-2 shrink-0 rounded-sm', row.swatch)}
                  />
                )}
                {row.label}
              </dt>
              <dd className='text-right'>{row.value}</dd>
            </Fragment>
          ))}
        </dl>
      </TooltipContent>
    </TapTooltip>
  )
}

// Tooltips in cards and tables open quickly, so a reader scanning across
// them is not left waiting on each one.
const HELP_DELAY = 150
// Long enough to move the pointer from a label onto its definition.
const HELP_CLOSE_DELAY = 150

/**
 * The change from the previous period: relative for counts and amounts,
 * in percentage points for shares. Nothing is shown before the previous
 * period has loaded, or when it had nothing to compare against.
 */
export function DeltaBadge(props: { delta: MetricDelta }) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const delta = props.delta
  if (delta.missing) {
    return (
      <span className='text-muted-foreground text-xs font-normal whitespace-nowrap'>
        {t('No data to compare')}
      </span>
    )
  }
  if (delta.previous === undefined) return null
  if (!delta.points && delta.previous === 0) {
    if (delta.current === 0) return null
    return (
      <span className='text-muted-foreground text-xs font-normal whitespace-nowrap'>
        {t('New this period')}
      </span>
    )
  }
  const change = delta.points
    ? delta.current - delta.previous
    : (delta.current - delta.previous) / Math.abs(delta.previous)
  // Below these, a change reads as flat rather than as a movement.
  const flat = delta.points
    ? Math.abs(change) < 0.001
    : Math.abs(change) < 0.005
  let tone: Tone = 'default'
  if (!flat && delta.better !== 'neutral') {
    const improved = delta.better === 'up' ? change > 0 : change < 0
    tone = improved ? 'good' : 'danger'
  }
  let arrow = '→'
  if (!flat) arrow = change > 0 ? '▲' : '▼'
  // A figure that more than doubled reads better as a multiple than as
  // a four-digit percentage.
  let amount = fmt.pct(Math.abs(change))
  if (delta.points) {
    amount = t('{{value}} pt', { value: (Math.abs(change) * 100).toFixed(1) })
  } else if (change >= 1) {
    amount = t('×{{value}}', {
      value: fmt.num(Math.round((delta.current / delta.previous) * 10) / 10),
    })
  }
  return (
    <span
      className={cn(
        'text-xs font-medium whitespace-nowrap tabular-nums',
        TONES[tone]
      )}
      title={t('Compared with the previous period of the same length')}
    >
      {arrow} {flat ? t('Flat') : amount}
    </span>
  )
}

export type TrendPoint = {
  /** The date or hour of the point, shown when it is read. */
  title: string
  value: number
  /** Set on a day the range covers only in part. */
  partial?: PartialMark
  /**
   * The previous period's value at the same position in the range (day 1
   * with day 1). Drawn as a quiet reference line, and read out after the
   * value. Absent when that period is not loaded or lies before the logs.
   */
  previous?: number
  /** Set on a previous day at either end of its period, which is part of a day too. */
  previousPartial?: boolean
  /**
   * Before the logs begin: drawn as a gap, read out as no data. The value is
   * ignored.
   */
  missing?: boolean
}

/**
 * A small line of a figure's values over the range, or a bar per point
 * when the values are amounts per day rather than a level. Hovering, or
 * focusing and pressing the arrow keys, marks the point under the pointer
 * and reads out its date and value.
 *
 * A day the range covers only in part is drawn dashed. When its whole day
 * is projected, the line runs to the projection and a hollow dot marks what
 * has come in so far; a bar shows the rest of the projection as an outline.
 */
export function Sparkline(props: {
  points: TrendPoint[]
  format: (value: number) => string
  label: string
  className?: string
  /** Draws a bar per point instead of a line. */
  bars?: boolean
}) {
  const { t } = useTranslation()
  const [active, setActive] = useState<number | null>(null)
  const points = props.points
  if (points.length < 2) return null
  const live = points.filter((point) => !point.missing)
  const values = live.map((point) => point.value)
  const projectedOf = (point: TrendPoint) => point.partial?.projected?.[0]
  // Where the line runs: a projected day at its projection.
  const shown = points.map((point) => projectedOf(point) ?? point.value)
  // The previous period's value at each position, where it has one.
  const reference = points.map((point) =>
    point.missing ? undefined : point.previous
  )
  const compared = reference.filter((value) => value !== undefined)
  const reach = live.map((point) => projectedOf(point) ?? point.value)
  const max = live.length > 0 ? Math.max(...values, ...reach, ...compared) : 1
  const min =
    live.length > 0 ? Math.min(0, ...values, ...reach, ...compared) : 0
  const span = max - min || 1
  const last = points.length - 1
  // A line puts its points on the edges; bars put each in its own column,
  // so every position across the chart belongs to one bar.
  const xOf = (index: number) =>
    props.bars ? ((index + 0.5) / points.length) * 100 : (index / last) * 100
  const yOf = (value: number) => 28 - ((value - min) / span) * 26
  const column = 100 / points.length
  const at = (index: number) =>
    `${xOf(index).toFixed(2)},${yOf(shown[index]).toFixed(2)}`
  // A segment that reaches a partial day is dashed; partial days sit only
  // at the ends, so the whole days between them form one solid run.
  let solid = ''
  let dashed = ''
  for (let index = 1; index <= last; index++) {
    // A gap before the logs: nothing is drawn across it.
    if (points[index - 1].missing || points[index].missing) continue
    const segment = `M${at(index - 1)} L${at(index)} `
    if (points[index - 1].partial || points[index].partial) dashed += segment
    else solid += segment
  }
  // The previous period's line: dashed through a segment that reaches a part
  // of a day, as its own line does.
  let referenceSolid = ''
  let referenceDashed = ''
  for (let index = 1; index <= last; index++) {
    const from = reference[index - 1]
    const to = reference[index]
    if (from === undefined || to === undefined) continue
    const segment = `M${xOf(index - 1).toFixed(2)},${yOf(from).toFixed(2)} L${xOf(index).toFixed(2)},${yOf(to).toFixed(2)} `
    if (points[index - 1].previousPartial || points[index].previousPartial) {
      referenceDashed += segment
    } else {
      referenceSolid += segment
    }
  }
  const whole = points
    .map((point, index) => (point.partial || point.missing ? -1 : index))
    .filter((index) => index >= 0)
  const firstWhole = whole.at(0) ?? 0
  const lastWhole = whole.at(-1) ?? 0
  const area =
    whole.length >= 2
      ? `M${xOf(firstWhole).toFixed(2)},30 ${whole
          .map((index) => `L${at(index)}`)
          .join(' ')} L${xOf(lastWhole).toFixed(2)},30 Z`
      : ''
  const nearest = (event: PointerEvent<HTMLDivElement>) => {
    const box = event.currentTarget.getBoundingClientRect()
    const share = (event.clientX - box.left) / Math.max(box.width, 1)
    const index = props.bars
      ? Math.floor(share * points.length)
      : Math.round(share * last)
    return Math.min(last, Math.max(0, index))
  }
  const point = active === null ? null : points[active]
  const x = active === null ? 0 : xOf(active)
  const latest = points[last]
  const pointProjected = point ? projectedOf(point) : undefined
  return (
    <div
      tabIndex={0}
      role='img'
      aria-label={t('{{label}} from {{first}} to {{last}}, latest {{value}}', {
        label: props.label,
        first: points[0].title,
        last: latest.title,
        value: latest.missing ? t('No data') : props.format(latest.value),
      })}
      // A finger dragging across reads point after point; a vertical drag
      // still scrolls the page.
      className={cn(
        'focus-visible:ring-ring/50 relative cursor-crosshair touch-pan-y rounded-sm outline-none focus-visible:ring-2',
        props.className
      )}
      onPointerDown={(event) => setActive(nearest(event))}
      onPointerMove={(event) => setActive(nearest(event))}
      // A lifted finger leaves too; its point stays read until a tap
      // elsewhere blurs the chart.
      onPointerLeave={(event) => {
        if (event.pointerType !== 'touch') setActive(null)
      }}
      // A tap focuses the chart after its pointerdown has picked a point.
      onFocus={() => setActive((current) => current ?? last)}
      onBlur={() => setActive(null)}
      onKeyDown={(event) => {
        if (event.key === 'ArrowLeft') {
          event.preventDefault()
          setActive((current) => Math.max(0, (current ?? last) - 1))
        } else if (event.key === 'ArrowRight') {
          event.preventDefault()
          setActive((current) => Math.min(last, (current ?? last) + 1))
        }
      }}
    >
      <svg
        aria-hidden
        viewBox='0 0 100 30'
        preserveAspectRatio='none'
        className='text-primary block h-8 w-full overflow-visible'
      >
        {props.bars ? (
          points.map(({ title, value, partial, missing }, index) => {
            if (missing) return null
            const projected = projectedOf(points[index])
            const lit = active === null || active === index
            const dim = lit ? 'opacity-70' : 'opacity-30'
            // A partial day's bar is lighter than a whole day's.
            let fill = dim
            if (partial) fill = lit ? 'opacity-40' : 'opacity-15'
            return (
              <g key={title}>
                <rect
                  x={index * column + column * 0.15}
                  width={column * 0.7}
                  y={Math.min(yOf(value), yOf(0))}
                  height={Math.abs(yOf(0) - yOf(value))}
                  className={cn('fill-current', fill)}
                />
                {projected !== undefined && projected > value && (
                  <rect
                    data-projected=''
                    x={index * column + column * 0.15}
                    width={column * 0.7}
                    y={yOf(projected)}
                    height={yOf(value) - yOf(projected)}
                    fill='none'
                    stroke='currentColor'
                    strokeWidth={1}
                    strokeDasharray='2 2'
                    vectorEffect='non-scaling-stroke'
                    className={dim}
                  />
                )}
              </g>
            )
          })
        ) : (
          <>
            {area && <path d={area} className='fill-current opacity-10' />}
            {solid && (
              <path
                d={solid}
                fill='none'
                stroke='currentColor'
                strokeWidth={1.5}
                vectorEffect='non-scaling-stroke'
                strokeLinejoin='round'
              />
            )}
            {dashed && (
              <path
                data-partial=''
                d={dashed}
                fill='none'
                stroke='currentColor'
                strokeWidth={1.5}
                strokeDasharray='3 3'
                vectorEffect='non-scaling-stroke'
                className='opacity-70'
              />
            )}
          </>
        )}
        {(referenceSolid || referenceDashed) && (
          // A thin, muted line: the previous period is a reference, not a series.
          <g className='text-muted-foreground' data-reference=''>
            {referenceSolid && (
              <path
                d={referenceSolid}
                fill='none'
                stroke='currentColor'
                strokeWidth={1}
                vectorEffect='non-scaling-stroke'
              />
            )}
            {referenceDashed && (
              <path
                data-partial=''
                d={referenceDashed}
                fill='none'
                stroke='currentColor'
                strokeWidth={1}
                strokeDasharray='2 2'
                vectorEffect='non-scaling-stroke'
              />
            )}
          </g>
        )}
      </svg>
      {!props.bars &&
        points.map((each, index) =>
          each.missing || projectedOf(each) === undefined ? null : (
            // What has come in so far, below the projection the line ends at.
            <span
              key={each.title}
              aria-hidden
              className='border-primary bg-background pointer-events-none absolute size-1.5 -translate-x-1/2 -translate-y-1/2 rounded-full border'
              style={{
                left: `${xOf(index)}%`,
                top: `${(yOf(each.value) / 30) * 100}%`,
              }}
            />
          )
        )}
      {point && (
        <>
          {!props.bars && !point.missing && (
            <>
              <span
                aria-hidden
                className='border-foreground/30 pointer-events-none absolute inset-y-0 border-l border-dashed'
                style={{ left: `${x}%` }}
              />
              <span
                aria-hidden
                className='bg-primary ring-background pointer-events-none absolute size-2 -translate-x-1/2 -translate-y-1/2 rounded-full ring-2'
                style={{
                  left: `${x}%`,
                  top: `${(yOf(point.value) / 30) * 100}%`,
                }}
              />
            </>
          )}
          <span
            role='status'
            className={cn(
              'bg-popover text-popover-foreground pointer-events-none absolute bottom-full mb-1 rounded-md border px-2 py-1 text-xs whitespace-nowrap shadow-sm',
              x < 20 && 'translate-x-0',
              x >= 20 && x <= 80 && '-translate-x-1/2',
              x > 80 && '-translate-x-full'
            )}
            style={{ left: `${x}%` }}
          >
            <span className='text-muted-foreground'>{point.title}</span>{' '}
            <span className='font-medium tabular-nums'>
              {point.missing ? t('No data') : props.format(point.value)}
            </span>
            {point.previous !== undefined && !point.missing && (
              <span className='text-muted-foreground tabular-nums'>
                {' · '}
                {t('Previous period')} {props.format(point.previous)}
              </span>
            )}
            {point.partial && (
              <span className='text-muted-foreground block'>
                {point.partial.note}
                {pointProjected !== undefined &&
                  ` · ${t('Expected for the whole day')} ${props.format(pointProjected)}`}
              </span>
            )}
            {point.previous !== undefined &&
              !point.missing &&
              point.previousPartial && (
                <span className='text-muted-foreground block'>
                  {t('Previous period, part of a day')}
                </span>
              )}
          </span>
        </>
      )}
    </div>
  )
}

// The value's full text, read out where the card cuts it short.
function valueTitle(value: ReactNode): string | undefined {
  if (typeof value === 'string') return value
  if (typeof value === 'number') return String(value)
  return undefined
}

const WIDE_COLUMNS: Record<number, string> = {
  4: 'lg:grid-cols-4',
  5: 'lg:grid-cols-5',
  6: 'lg:grid-cols-6',
}

const WIDE_SPANS: Record<number, string> = {
  2: 'lg:col-span-2',
  3: 'lg:col-span-3',
  4: 'lg:col-span-4',
}

export function MetricGrid(props: {
  items: MetricItem[]
  loading?: boolean
  /** Replaces the column counts, for a row of fewer than six figures. */
  className?: string
}) {
  const fmt = useInsightsFormat()
  // A caller's own columns stand; otherwise the rows are filled evenly.
  const layout = props.className
    ? undefined
    : metricLayout(props.items.map((item) => (item.featured ? 2 : 1)))
  return (
    <TooltipProvider delay={HELP_DELAY}>
      <dl
        className={cn(
          'grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6',
          layout && WIDE_COLUMNS[layout.columns],
          props.className
        )}
      >
        {props.items.map((item, index) => {
          // A missing figure draws nothing that reads as a value.
          const shown = !props.loading && !item.missing
          return (
            <Card
              key={item.label}
              data-card-hover='false'
              className={cn(
                'bg-muted/20 gap-1 px-3 py-2.5',
                item.featured && 'col-span-2 sm:col-span-3 lg:col-span-2',
                layout && WIDE_SPANS[layout.spans[index]]
              )}
            >
              <dt className='text-muted-foreground truncate text-xs'>
                <HelpLabel label={item.label} help={item.help} />
              </dt>
              <dd
                className={cn(
                  'flex min-w-0 items-baseline gap-2 font-semibold tabular-nums',
                  item.featured ? 'text-2xl' : 'text-xl'
                )}
              >
                {props.loading && <Skeleton className='h-7 w-16' />}
                {!props.loading && item.missing && (
                  <span className='text-muted-foreground'>-</span>
                )}
                {shown && (
                  <span
                    className={cn('truncate', TONES[item.tone ?? 'default'])}
                    title={valueTitle(item.value)}
                  >
                    {item.value}
                  </span>
                )}
                {item.featured && item.delta && shown && (
                  <DeltaBadge delta={item.delta} />
                )}
              </dd>
              {!item.featured && item.delta && shown && (
                <dd className='-mt-0.5 leading-none'>
                  <DeltaBadge delta={item.delta} />
                </dd>
              )}
              {item.meter && shown && (
                <dd className='py-0.5'>
                  <Meter
                    value={item.meter.value * 100}
                    tone={item.meter.tone}
                    label={item.meter.label}
                  />
                </dd>
              )}
              {item.featured && item.trend && shown && (
                <dd className='-mx-0.5'>
                  <Sparkline
                    points={item.trend}
                    format={item.trendFormat ?? fmt.num}
                    label={item.label}
                    bars={item.trendBars}
                  />
                </dd>
              )}
              {item.hint != null && (
                <dd
                  className='text-muted-foreground line-clamp-2 text-xs'
                  title={typeof item.hint === 'string' ? item.hint : undefined}
                >
                  {item.hint}
                </dd>
              )}
            </Card>
          )
        })}
      </dl>
    </TooltipProvider>
  )
}

export type BarPoint = {
  lineValue?: number
  key: string | number
  /** The date or hour, shown atop the tooltip. */
  title: string
  /**
   * A short axis label. When any point has one, only those points are
   * labelled, and each starts a new segment (a day in an hourly series).
   */
  axis?: string
  /** Stacked segments, bottom first, one per series. */
  values: number[]
  /** Further figures listed in the tooltip below the series. */
  extra?: { label: string; value: string }[]
  /** A period still filling, such as the open hour: drawn faint, read out as in progress. */
  faded?: boolean
  /** Warning or danger recolors the bar; other tones leave its series colors. */
  tone?: Tone
  /** Set on a day the range covers only in part. */
  partial?: PartialMark
  /**
   * The previous period's total at the same position, drawn as a thin muted
   * line through the bars and read out after the total.
   */
  previous?: number
  /** Set on a previous day at either end of its period, which is part of a day too. */
  previousPartial?: boolean
  /**
   * Before the logs begin: no bar, read out as no data. The values are
   * ignored, so a missing hour is never zero.
   */
  missing?: boolean
}

export type BarSeriesItem = {
  label: string
  format?: (value: number) => string
  /** A shorter form for the axis and the bar labels, such as $1.5K. */
  compact?: (value: number) => string
  /** A background series, such as the remainder of a whole, drawn grey. */
  muted?: boolean
  /**
   * A series drawn above the axis when it is small beside the others: it
   * does not set the axis, its bars run to the top, and its readout still
   * gives the value. Grouped bars only.
   */
  offScale?: boolean
}

const SEGMENT_COLORS = [
  'bg-primary/60 group-hover/bar:bg-primary group-focus-visible/bar:bg-primary',
  'bg-sky-500/60 group-hover/bar:bg-sky-500 group-focus-visible/bar:bg-sky-500',
  'bg-amber-500/60 group-hover/bar:bg-amber-500 group-focus-visible/bar:bg-amber-500',
  'bg-rose-500/60 group-hover/bar:bg-rose-500 group-focus-visible/bar:bg-rose-500',
]
// The rest of a partial day's projected whole: an outline, since it has not
// happened.
const PROJECTED_OUTLINE =
  'border-muted-foreground/60 rounded-t-[3px] border border-b-0 border-dashed'

const MUTED_SEGMENT =
  'bg-muted-foreground/25 group-hover/bar:bg-muted-foreground/45 group-focus-visible/bar:bg-muted-foreground/45'

// A flagged bar, such as a spike, wears its tone over its series colors.
const BAR_TONES: Partial<Record<Tone, string>> = {
  warning: METER_TONES.warning,
  danger: METER_TONES.danger,
}

const DOT_COLORS = ['bg-primary', 'bg-sky-500', 'bg-amber-500', 'bg-rose-500']
const MUTED_DOT = 'bg-muted-foreground/40'

// Gridlines on the value axis, and the most labels the time axis carries.
const VALUE_TICKS = 4
const AXIS_LABELS = 7
// From this figure an axis and a bar total read in short form (10.3B).
const SHORT_FROM = 1_000_000
// A series this short labels each bar with its total.
const LABELLED_BARS = 14
// A series up to this long keeps a gap between its bars.
const SPACED_BARS = 60
// A phone-width chart's plot area, and the width a bar label's character
// takes at its 10px size; labels that would not fit are left to the tooltip.
const NARROW_PLOT_PX = 280
const LABEL_CHAR_PX = 6

/** The smallest round step (1, 2, 2.5 or 5 × 10^n) at least value. */
function niceStep(value: number) {
  if (value <= 0) return 1
  const magnitude = 10 ** Math.floor(Math.log10(value))
  const step = [1, 2, 2.5, 5, 10].find((n) => n * magnitude >= value) ?? 10
  return step * magnitude
}

/**
 * A bar per point with a gridded value axis and a labelled time axis.
 * Hovering or focusing a bar shows each series' value; the tooltip opens
 * at once and follows the pointer from bar to bar.
 *
 * A day the range covers only in part is drawn lighter, and the rest of
 * its projected whole day, when it has one, as a dashed outline on top.
 */
export function BarSeries(props: {
  lineLabel?: string
  points: BarPoint[]
  series: BarSeriesItem[]
  className?: string
  ariaLabel: string
  /** Draws the series side by side to compare them, instead of stacking parts of a whole. */
  grouped?: boolean
  /** A level to read the bars against, such as the pool's slots: a dashed line, listed in each bar's readout. */
  reference?: { value: number; label: string }
  /**
   * Scales the line from just under its lowest value rather than from zero,
   * so a large level's daily moves show.
   */
  lineFit?: boolean
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const formatOf = (index: number) =>
    props.series[index]?.format ?? props.series[0]?.format ?? fmt.num
  const sum = (values: number[]) => values.reduce((a, b) => a + b, 0)
  const reference = props.reference
  // The values that set the axis: an off-scale series does not.
  const scaled = (values: number[]) =>
    values.filter((_, index) => !props.series[index]?.offScale)
  // A partial day's projection is the height its outline reaches. A missing
  // point has no height.
  const reachOf = (point: BarPoint) =>
    point.missing ? [] : (point.partial?.projected ?? point.values)
  const max = Math.max(
    0,
    reference?.value ?? 0,
    ...props.points.map((point) => {
      const values = point.missing ? [] : point.values
      const total = props.grouped
        ? Math.max(0, ...scaled(values), ...scaled(reachOf(point)))
        : Math.max(sum(values), sum(reachOf(point)))
      return Math.max(total, point.missing ? 0 : (point.previous ?? 0))
    })
  )
  const step = niceStep(max / VALUE_TICKS)
  const top = max > 0 ? Math.ceil(max / step) * step : 1
  const ticks = Array.from(
    { length: Math.round(top / step) + 1 },
    (_, index) => index * step
  )
  // Past a million the axis and the bar totals read in short form; the
  // readout keeps the full figure.
  const axisFormat =
    props.series[0]?.compact ??
    props.series[0]?.format ??
    (top >= SHORT_FROM ? fmt.numCompact : fmt.num)
  // An axis finer than its format prints one label on several ticks (0.1%
  // three times under a top of 0.1%): then only the ends are labelled, which
  // are where their labels say.
  const tickLabels = ticks.map((tick) => axisFormat(tick))
  const tickLabelled = (index: number) =>
    new Set(tickLabels).size === tickLabels.length ||
    index === 0 ||
    index === ticks.length - 1
  const heightOf = (value: number) => `${Math.min(value / top, 1) * 100}%`
  const stacked = props.series.length > 1 && !props.grouped
  const count = props.points.length
  const segmented = props.points.some((point) => point.axis)
  // Labelled points: segment starts, or evenly spaced titles. Either way,
  // thinned so the labels never crowd.
  const candidates = props.points
    .map((point, index) => ({ index, text: point.axis ?? point.title }))
    .filter((_, index) => !segmented || props.points[index].axis)
  const short = count <= LABELLED_BARS
  // A grouped bar has no single total to print above it.
  const barLabels = short && !props.grouped
  const labelChars = Math.max(
    0,
    ...props.points.map((point) => axisFormat(sum(point.values)).length)
  )
  const labelsCrowdNarrow =
    count * (labelChars * LABEL_CHAR_PX + 4) > NARROW_PLOT_PX
  // The space between bars sits inside each bar's hover area, so every point
  // across the chart answers the pointer. A dense series, such as a week of
  // hours in a narrow panel, has no room for it and draws bars edge to edge.
  const spaced = count <= SPACED_BARS
  const every = short
    ? 1
    : Math.max(1, Math.ceil(candidates.length / AXIS_LABELS))
  const labels = candidates.filter((_, index) => index % every === 0)
  const colorOf = (index: number) =>
    props.series[index]?.muted
      ? MUTED_SEGMENT
      : SEGMENT_COLORS[index % SEGMENT_COLORS.length]
  const dotOf = (index: number) =>
    props.series[index]?.muted
      ? MUTED_DOT
      : DOT_COLORS[index % DOT_COLORS.length]
  // The previous period's totals as a line through the bar centres, dashed
  // through a segment that reaches a part of a day.
  const centreOf = (index: number) => ((index + 0.5) / count) * 100
  const heightAt = (value: number) => 100 - (value / top) * 100
  const before = (point: BarPoint) =>
    point.missing ? undefined : point.previous
  const lineValues = props.lineLabel
    ? props.points.map((point) => (point.missing ? undefined : point.lineValue))
    : []
  const showLine = lineValues.some((value) => value != null)
  const drawn = lineValues.filter((value): value is number => value != null)
  const lineMax = Math.max(0, ...drawn)
  const lineMin = props.lineFit && drawn.length ? Math.min(...drawn) : 0
  // A flat fitted line still gets a step, so it sits inside the plot.
  const lineStep = niceStep(
    (lineMax - lineMin || (props.lineFit ? lineMax / 10 : 0)) / 4
  )
  const lineBottom =
    lineMin > 0 ? Math.max(0, Math.floor(lineMin / lineStep) * lineStep) : 0
  const lineTop =
    lineMax > 0
      ? Math.max(
          Math.ceil(lineMax / lineStep) * lineStep,
          lineBottom + lineStep
        )
      : 1
  const lineAt = (value: number) =>
    ((value - lineBottom) / (lineTop - lineBottom)) * 100
  const linePath = lineValues
    .map((value, index) => {
      if (value == null) return ''
      const command = lineValues[index - 1] == null ? 'M' : 'L'
      return `${command}${centreOf(index)},${100 - lineAt(value)}`
    })
    .join(' ')
  let referenceSolid = ''
  let referenceDashed = ''
  for (let index = 1; index < count; index++) {
    const from = before(props.points[index - 1])
    const to = before(props.points[index])
    if (from === undefined || to === undefined) continue
    const segment = `M${centreOf(index - 1).toFixed(2)},${heightAt(from).toFixed(2)} L${centreOf(index).toFixed(2)},${heightAt(to).toFixed(2)} `
    if (
      props.points[index - 1].previousPartial ||
      props.points[index].previousPartial
    ) {
      referenceDashed += segment
    } else {
      referenceSolid += segment
    }
  }
  return (
    <div className={cn('grid gap-2', props.className)}>
      <div
        className={cn(
          'grid gap-x-2',
          showLine
            ? 'grid-cols-[auto_minmax(0,1fr)_auto]'
            : 'grid-cols-[auto_minmax(0,1fr)]'
        )}
      >
        <div
          aria-hidden
          className={cn(
            'text-muted-foreground relative h-40 text-right text-[10px] tabular-nums',
            barLabels && 'mt-4'
          )}
        >
          {ticks.map((tick, index) => (
            <span
              key={tick}
              className='block translate-y-1/2 leading-none whitespace-nowrap'
              style={{
                position: 'absolute',
                right: 0,
                bottom: `${(tick / top) * 100}%`,
              }}
            >
              {tickLabelled(index) ? tickLabels[index] : ''}
            </span>
          ))}
          {/* Holds the column's width when every label is absolute. */}
          <span className='invisible block h-0 leading-none'>
            {axisFormat(top)}
          </span>
        </div>
        <div className={cn('relative h-40', barLabels && 'mt-4')}>
          <div aria-hidden className='pointer-events-none absolute inset-0'>
            {ticks.map((tick) => (
              <span
                key={tick}
                className={cn(
                  'absolute inset-x-0 border-t',
                  tick === 0
                    ? 'border-border'
                    : 'border-border/50 border-dashed'
                )}
                style={{ bottom: `${(tick / top) * 100}%` }}
              />
            ))}
            {reference && reference.value > 0 && (
              <span
                aria-hidden
                className='border-foreground/30 absolute inset-x-0 border-t border-dashed'
                style={{ bottom: `${(reference.value / top) * 100}%` }}
              />
            )}
          </div>
          <TooltipProvider delay={0}>
            <ol
              className='relative flex h-full items-end'
              aria-label={props.ariaLabel}
            >
              {props.points.map((point, pointIndex) => {
                const missing = point.missing === true
                const total = missing ? 0 : sum(point.values)
                const rows: {
                  id: string
                  label: string
                  value: string
                  dot: string
                }[] = missing
                  ? []
                  : point.values.map((value, index) => ({
                      id: `series-${index}`,
                      label: props.series[index]?.label ?? '',
                      value: formatOf(index)(value),
                      dot: dotOf(index),
                    }))
                if (!missing && stacked) {
                  rows.push({
                    id: 'total',
                    label: t('Total'),
                    value: formatOf(0)(total),
                    dot: '',
                  })
                }
                if (!missing && props.lineLabel && point.lineValue != null) {
                  rows.push({
                    id: 'line',
                    label: props.lineLabel,
                    value: formatOf(0)(point.lineValue),
                    dot: 'bg-amber-500',
                  })
                }
                if (!missing && reference) {
                  rows.push({
                    id: 'reference',
                    label: reference.label,
                    value: formatOf(0)(reference.value),
                    dot: '',
                  })
                }
                if (!missing && point.previous !== undefined) {
                  rows.push({
                    id: 'previous',
                    label: point.previousPartial
                      ? t('Previous period, part of a day')
                      : t('Previous period'),
                    value: formatOf(0)(point.previous),
                    dot: '',
                  })
                }
                const title = point.faded
                  ? t('{{time}} (in progress)', { time: point.title })
                  : point.title
                const toned = point.tone ? BAR_TONES[point.tone] : undefined
                const segmentClass = (index: number) =>
                  cn(
                    toned && !props.series[index]?.muted
                      ? toned
                      : colorOf(index),
                    point.faded && 'opacity-50'
                  )
                const projected = point.partial?.projected
                // What the whole day is expected to come to: per series
                // when they are compared, or as one total.
                let expected: { id: string; label: string; value: string }[] =
                  []
                if (projected && props.grouped && projected.length > 1) {
                  expected = projected.map((value, index) => ({
                    id: `expected-${index}`,
                    label: props.series[index]?.label ?? '',
                    value: formatOf(index)(value),
                  }))
                } else if (projected) {
                  expected = [
                    {
                      id: 'expected',
                      label: t('Expected for the whole day'),
                      value: formatOf(0)(sum(projected)),
                    },
                  ]
                }
                const ariaLabel = [
                  title,
                  ...(missing ? [t('No data')] : []),
                  ...(point.partial ? [point.partial.note] : []),
                  ...rows.map((row) => `${row.label} ${row.value}`),
                  ...expected.map((row, index) =>
                    expected.length > 1 && index === 0
                      ? `${t('Expected for the whole day')}: ${row.label} ${row.value}`
                      : `${row.label} ${row.value}`
                  ),
                  ...(point.extra ?? []).map(
                    (row) => `${row.label} ${row.value}`
                  ),
                ].join(', ')
                return (
                  // The item is the trigger itself: a trigger inside an item
                  // left a sub-pixel sliver at some item edges that the
                  // pointer reached without reaching any bar.
                  <TapTooltip key={point.key}>
                    <TapTooltipTrigger
                      render={
                        <li
                          tabIndex={0}
                          aria-label={ariaLabel}
                          className={cn(
                            'group/bar focus-visible:ring-ring/50 hover:bg-muted/40 data-popup-open:bg-muted/40 flex h-full min-w-0 flex-1 flex-col-reverse items-stretch justify-start rounded-sm outline-none focus-visible:ring-3',
                            spaced && 'px-px sm:px-[3px]',
                            // A segment's divider is part of its first bar,
                            // so pointing at the line still reads that bar.
                            segmented &&
                              point.axis &&
                              pointIndex > 0 &&
                              'border-border/70 rounded-l-none border-l border-dashed'
                          )}
                        />
                      }
                    >
                      {total > 0 && props.grouped && (
                        <span className='flex h-full items-end gap-px'>
                          {point.values.map((value, index) => (
                            <span
                              key={rows[index].id}
                              className='flex h-full min-w-0 flex-1 flex-col justify-end'
                            >
                              {projected && projected[index] > value && (
                                <span
                                  data-projected=''
                                  className={PROJECTED_OUTLINE}
                                  style={{
                                    height: `${((projected[index] - value) / top) * 100}%`,
                                  }}
                                />
                              )}
                              <span
                                className={cn(
                                  'rounded-t-[3px]',
                                  projected &&
                                    projected[index] > value &&
                                    'rounded-t-none',
                                  segmentClass(index),
                                  point.partial && 'opacity-50'
                                )}
                                style={{ height: heightOf(value) }}
                              />
                            </span>
                          ))}
                        </span>
                      )}
                      {total > 0 &&
                        !props.grouped &&
                        point.values.map((value, index) => (
                          <span
                            key={rows[index].id}
                            className={cn(
                              'w-full first:rounded-b-none last:rounded-t-[3px]',
                              segmentClass(index),
                              point.partial && 'opacity-50'
                            )}
                            style={{ height: heightOf(value) }}
                          />
                        ))}
                      {total > 0 &&
                        !props.grouped &&
                        projected &&
                        sum(projected) > total && (
                          <span
                            data-projected=''
                            className={cn('w-full', PROJECTED_OUTLINE)}
                            style={{
                              height: `${((sum(projected) - total) / top) * 100}%`,
                            }}
                          />
                        )}
                      {barLabels && total > 0 && (
                        <span
                          aria-hidden
                          className={cn(
                            'text-muted-foreground truncate pb-0.5 text-center text-[10px] leading-none tabular-nums',
                            labelsCrowdNarrow && 'max-sm:hidden'
                          )}
                        >
                          {axisFormat(total)}
                        </span>
                      )}
                    </TapTooltipTrigger>
                    <TooltipContent className='block min-w-40 py-2'>
                      <p
                        className={cn(
                          'font-semibold',
                          point.partial ? 'mb-0.5' : 'mb-1.5'
                        )}
                      >
                        {title}
                      </p>
                      {point.partial && (
                        <p className='mb-1.5 opacity-80'>
                          {point.partial.note}
                        </p>
                      )}
                      <dl className='grid grid-cols-[1fr_auto] gap-x-4 gap-y-1'>
                        {rows.map((row) => (
                          <div key={row.id} role='list' className='contents'>
                            <dt
                              className={cn(
                                'flex items-center gap-1.5 opacity-80',
                                row.id === 'total' && 'font-medium opacity-100'
                              )}
                            >
                              {row.dot && (
                                <span
                                  className={cn('size-2 rounded-sm', row.dot)}
                                />
                              )}
                              {row.label}
                            </dt>
                            <dd
                              className={cn(
                                'text-right tabular-nums',
                                row.id === 'total' && 'font-medium'
                              )}
                            >
                              {row.value}
                            </dd>
                          </div>
                        ))}
                        {missing && (
                          <dt className='col-span-2 opacity-80'>
                            {t('No data')}
                          </dt>
                        )}
                        {(missing ? [] : (point.extra ?? [])).map((row) => (
                          <div key={row.label} role='list' className='contents'>
                            <dt className='opacity-80'>{row.label}</dt>
                            <dd className='text-right tabular-nums'>
                              {row.value}
                            </dd>
                          </div>
                        ))}
                        {expected.length > 1 && (
                          <dt className='col-span-2 mt-1 font-medium'>
                            {t('Expected for the whole day')}
                          </dt>
                        )}
                        {expected.map((row) => (
                          <div key={row.id} role='list' className='contents'>
                            <dt
                              className={cn(
                                'opacity-80',
                                expected.length === 1 && 'mt-1'
                              )}
                            >
                              {row.label}
                            </dt>
                            <dd
                              className={cn(
                                'text-right tabular-nums',
                                expected.length === 1 && 'mt-1'
                              )}
                            >
                              ≈ {row.value}
                            </dd>
                          </div>
                        ))}
                      </dl>
                    </TooltipContent>
                  </TapTooltip>
                )
              })}
            </ol>
          </TooltipProvider>
          {(referenceSolid || referenceDashed) && (
            <svg
              aria-hidden
              viewBox='0 0 100 100'
              preserveAspectRatio='none'
              className='text-muted-foreground pointer-events-none absolute inset-0 size-full overflow-visible'
            >
              {referenceSolid && (
                <path
                  data-reference=''
                  d={referenceSolid}
                  fill='none'
                  stroke='currentColor'
                  strokeWidth={1}
                  vectorEffect='non-scaling-stroke'
                />
              )}
              {referenceDashed && (
                <path
                  data-reference=''
                  data-partial=''
                  d={referenceDashed}
                  fill='none'
                  stroke='currentColor'
                  strokeWidth={1}
                  strokeDasharray='2 2'
                  vectorEffect='non-scaling-stroke'
                />
              )}
            </svg>
          )}
          {showLine && (
            <div
              aria-hidden
              className='pointer-events-none absolute inset-0 text-amber-600 dark:text-amber-400'
            >
              <svg
                viewBox='0 0 100 100'
                preserveAspectRatio='none'
                className='size-full overflow-visible'
              >
                <path
                  data-line={props.lineLabel}
                  d={linePath}
                  fill='none'
                  stroke='currentColor'
                  strokeWidth={2}
                  vectorEffect='non-scaling-stroke'
                />
              </svg>
              {lineValues.map(
                (value, index) =>
                  value != null && (
                    <span
                      key={props.points[index].key}
                      className='absolute size-1.5 -translate-x-1/2 translate-y-1/2 rounded-full bg-current'
                      style={{
                        left: `${centreOf(index)}%`,
                        bottom: `${lineAt(value)}%`,
                      }}
                    />
                  )
              )}
            </div>
          )}
        </div>
        {showLine && (
          <div
            aria-hidden
            className={cn(
              'flex h-40 flex-col justify-between text-[10px] leading-none text-amber-700 tabular-nums dark:text-amber-400',
              barLabels && 'mt-4'
            )}
          >
            <span className='-translate-y-1/2'>{axisFormat(lineTop)}</span>
            <span>{axisFormat((lineTop + lineBottom) / 2)}</span>
            <span className='translate-y-1/2'>{axisFormat(lineBottom)}</span>
          </div>
        )}
        <span aria-hidden />
        <div
          aria-hidden
          className='text-muted-foreground relative mt-1 h-3 text-[10px] leading-none tabular-nums'
        >
          {labels.map((label) => {
            // A segment's label sits at its start; a bar's under its centre.
            const offset = segmented ? label.index : label.index + 0.5
            const position = (offset / Math.max(count, 1)) * 100
            return (
              <span
                key={label.index}
                className={cn(
                  'absolute whitespace-nowrap',
                  !segmented &&
                    position > 4 &&
                    position < 96 &&
                    '-translate-x-1/2',
                  !segmented && position >= 96 && '-translate-x-full'
                )}
                style={{ left: `${Math.min(position, 100)}%` }}
              >
                {label.text}
              </span>
            )
          })}
        </div>
      </div>
      {(props.series.length > 1 || showLine) && (
        <ul className='text-muted-foreground flex flex-wrap gap-3 text-xs'>
          {props.series.map((item, index) => (
            <li key={item.label} className='flex items-center gap-1.5'>
              <span className={cn('size-2 rounded-sm', dotOf(index))} />
              {item.label}
            </li>
          ))}
          {showLine && (
            <li className='flex items-center gap-1.5 text-amber-700 dark:text-amber-400'>
              <span className='h-0.5 w-4 bg-current' />
              {props.lineLabel}
            </li>
          )}
        </ul>
      )}
    </div>
  )
}

/**
 * Horizontal share bars for a breakdown. Hovering or focusing a row shows
 * its full name, which the row may truncate, with its count and share.
 */
export function Breakdown(props: {
  items: NamedCount[] | null | undefined
  label?: (name: string) => string
  empty: string
  /** The source is loading or failed: shown instead of the empty sentence. Ignored once there are items. */
  state?: TableState
}) {
  const { t } = useTranslation()
  const fmt = useInsightsFormat()
  const items = props.items ?? []
  const total = items.reduce((sum, item) => sum + item.count, 0)
  if (items.length === 0) {
    return <EmptyState state={props.state} empty={props.empty} />
  }
  return (
    <TooltipProvider delay={0}>
      <ul className='-mx-1.5 grid gap-0.5 text-sm'>
        {items.map((item) => {
          const name = props.label ? props.label(item.name) : item.name
          const share = total ? item.count / total : 0
          return (
            <li key={item.name} className='min-w-0'>
              <TapTooltip>
                <TapTooltipTrigger
                  render={
                    <div
                      tabIndex={0}
                      aria-label={`${name}: ${fmt.num(item.count)}, ${fmt.pct(share)}`}
                      className='group/row hover:bg-muted/50 data-popup-open:bg-muted/50 focus-visible:ring-ring/50 grid grid-cols-1 gap-1 rounded-md px-1.5 py-1 outline-none focus-visible:ring-2'
                    />
                  }
                >
                  <div className='flex items-center justify-between gap-2'>
                    <span className='truncate'>{name}</span>
                    <span className='text-muted-foreground shrink-0 tabular-nums'>
                      {fmt.num(item.count)} · {fmt.pct(share)}
                    </span>
                  </div>
                  <div className='bg-muted h-1.5 overflow-hidden rounded-full'>
                    <div
                      className='bg-primary/60 group-hover/row:bg-primary group-focus-visible/row:bg-primary h-full rounded-full transition-colors'
                      style={{ width: `${share * 100}%` }}
                    />
                  </div>
                </TapTooltipTrigger>
                <TooltipContent className='block max-w-sm py-2'>
                  <p className='mb-1 font-semibold break-words'>{name}</p>
                  <p className='tabular-nums opacity-80'>
                    {t('{{count}} of {{total}} · {{share}}', {
                      count: fmt.num(item.count),
                      total: fmt.num(total),
                      share: fmt.pct(share),
                    })}
                  </p>
                </TooltipContent>
              </TapTooltip>
            </li>
          )
        })}
      </ul>
    </TooltipProvider>
  )
}

export type Column<T> = {
  key: string
  label: string
  /** What the column means, shown when its header is hovered or focused. */
  hint?: string
  align?: 'right'
  /** The header sorts the table through the table's onSort. */
  sortable?: boolean
  render: (row: T) => ReactNode
}

/** A run of rows under one heading; rows with the same key share it. */
export type TableSection = { key: string | number; label: ReactNode }

export type TableSort = { key: string; dir: 'asc' | 'desc' }

// Rows a table shows at once. A longer list pages, so a view with several
// long tables stays short and renders only what is on screen.
const TABLE_PAGE_SIZE = 10

export function SimpleTable<T>(props: {
  columns: Column<T>[]
  rows: T[] | null | undefined
  rowKey: (row: T, index: number) => string | number
  empty: string
  /** Fades a row whose figures carry little weight, such as a small sample. */
  faded?: (row: T) => boolean
  /**
   * Draws each row as a card below the sm breakpoint, where a wide table
   * would scroll sideways; the table shows from sm up.
   */
  card?: (row: T) => ReactNode
  /** The source is loading or failed: shown instead of the empty sentence. Ignored once there are rows. */
  state?: TableState
  /**
   * The order the rows arrive in, marked on its column's header. The caller
   * sorts the rows; a sortable header asks for an order through onSort.
   */
  sort?: TableSort
  onSort?: (key: string) => void
  /**
   * Splits the rows into sections: a heading row goes before the first row of
   * each section, and again at the top of a page that starts inside one.
   */
  section?: (row: T) => TableSection
}) {
  const { t } = useTranslation()
  const [page, setPage] = useState(0)
  // A new order starts from the first page.
  const order = props.sort ? `${props.sort.key}:${props.sort.dir}` : ''
  const [pagedOrder, setPagedOrder] = useState(order)
  if (pagedOrder !== order) {
    setPagedOrder(order)
    setPage(0)
  }
  const rows = props.rows ?? []
  if (rows.length === 0) {
    return <EmptyState state={props.state} empty={props.empty} />
  }
  const pages = Math.ceil(rows.length / TABLE_PAGE_SIZE)
  // A refresh can shorten the list below the page being read.
  const current = Math.min(page, pages - 1)
  const offset = current * TABLE_PAGE_SIZE
  const visible = rows.slice(offset, offset + TABLE_PAGE_SIZE)
  const sectionAt = (index: number): TableSection | undefined => {
    if (!props.section) return undefined
    const current = props.section(visible[index])
    if (index > 0 && props.section(visible[index - 1]).key === current.key) {
      return undefined
    }
    return current
  }
  return (
    <TooltipProvider delay={HELP_DELAY}>
      {props.card && (
        <ul className='grid gap-2 sm:hidden'>
          {visible.map((row, index) => {
            const section = sectionAt(index)
            return (
              <Fragment key={props.rowKey(row, offset + index)}>
                {section && (
                  <li className='text-muted-foreground pt-2 text-xs font-medium'>
                    {section.label}
                  </li>
                )}
                <li
                  className={cn(
                    'rounded-md border p-3 tabular-nums',
                    props.faded?.(row) && 'text-muted-foreground'
                  )}
                >
                  {props.card?.(row)}
                </li>
              </Fragment>
            )
          })}
        </ul>
      )}
      <div
        className={cn('-mx-4 overflow-x-auto', props.card && 'hidden sm:block')}
      >
        <Table>
          <TableHeader>
            <TableRow>
              {props.columns.map((column) => {
                const sorted =
                  props.sort?.key === column.key ? props.sort.dir : undefined
                const sortable = column.sortable && props.onSort
                return (
                  <TableHead
                    key={column.key}
                    aria-sort={sorted ? ARIA_SORT[sorted] : undefined}
                    className={cn(
                      'text-muted-foreground h-9 text-xs first:pl-4 last:pr-4',
                      column.align === 'right' && 'text-right',
                      sorted && 'text-foreground'
                    )}
                  >
                    {sortable ? (
                      <span
                        className={cn(
                          'inline-flex items-center gap-1',
                          column.align === 'right' && 'flex-row-reverse'
                        )}
                      >
                        <HelpLabel label={column.label} help={column.hint} />
                        <SortButton
                          label={column.label}
                          dir={sorted}
                          onClick={() => props.onSort?.(column.key)}
                        />
                      </span>
                    ) : (
                      <HelpLabel label={column.label} help={column.hint} />
                    )}
                  </TableHead>
                )
              })}
            </TableRow>
          </TableHeader>
          <TableBody className='[&>tr]:h-10'>
            {visible.map((row, index) => {
              const section = sectionAt(index)
              return (
                <Fragment key={props.rowKey(row, offset + index)}>
                  {section && (
                    <TableRow className='bg-muted/50'>
                      <TableHead
                        scope='colgroup'
                        colSpan={props.columns.length}
                        className='h-8 pl-4 text-xs font-medium'
                      >
                        {section.label}
                      </TableHead>
                    </TableRow>
                  )}
                  <TableRow
                    className={cn(
                      props.faded?.(row) && 'text-muted-foreground'
                    )}
                  >
                    {props.columns.map((column) => (
                      <TableCell
                        key={column.key}
                        className={cn(
                          'py-1.5 tabular-nums first:pl-4 last:pr-4',
                          column.align === 'right' && 'text-right'
                        )}
                      >
                        {column.render(row)}
                      </TableCell>
                    ))}
                  </TableRow>
                </Fragment>
              )
            })}
          </TableBody>
        </Table>
      </div>
      {pages > 1 && (
        <div className='text-muted-foreground flex items-center justify-end gap-2 pt-2 text-xs tabular-nums'>
          <span>
            {t('Page {{current}} of {{total}}', {
              current: current + 1,
              total: pages,
            })}
          </span>
          <Button
            variant='outline'
            size='icon-sm'
            aria-label={t('Previous page')}
            disabled={current === 0}
            onClick={() => setPage(current - 1)}
          >
            <ChevronLeft />
          </Button>
          <Button
            variant='outline'
            size='icon-sm'
            aria-label={t('Next page')}
            disabled={current === pages - 1}
            onClick={() => setPage(current + 1)}
          >
            <ChevronRight />
          </Button>
        </div>
      )}
    </TooltipProvider>
  )
}

/** A table or breakdown whose source has not given it rows: loading, or failed. */
export type TableState = 'loading' | 'error'

/**
 * What a list with no rows says: a skeleton while its source loads, that it
 * could not be read when the source failed, and only then the empty
 * sentence, so an unknown never reads as none.
 */
function EmptyState(props: { state?: TableState; empty: string }) {
  const { t } = useTranslation()
  if (props.state === 'loading') {
    return (
      <div role='status' aria-label={t('Loading...')} className='grid gap-2'>
        <Skeleton className='h-4 w-full' />
        <Skeleton className='h-4 w-full' />
      </div>
    )
  }
  if (props.state === 'error') {
    return (
      <p className='text-muted-foreground text-xs'>{t('Could not be read')}</p>
    )
  }
  return <p className='text-muted-foreground text-xs'>{props.empty}</p>
}

/**
 * A count with its rate beside it, in a fixed-width muted column, so both
 * line up when a table is read down.
 */
export function CountRate(props: { count: string; rate: string }) {
  return (
    <span className='inline-flex items-baseline justify-end gap-2'>
      <span>{props.count}</span>
      <span className='text-muted-foreground w-12 text-xs'>{props.rate}</span>
    </span>
  )
}

/**
 * A user's name and id. In a table cell, whose text does not wrap, a long
 * name is cut short with its full text on hover; the id always shows.
 */
export function UserLabel(props: { user_id: number; username: string }) {
  const name = props.username || '-'
  return (
    <span className='inline-flex max-w-full items-baseline gap-1'>
      <span className='max-w-40 truncate' title={name}>
        {name}
      </span>
      <span className='text-muted-foreground shrink-0 font-mono text-xs'>
        #{props.user_id}
      </span>
    </span>
  )
}

export function TruncatedNotice(props: { show: boolean }) {
  const { t } = useTranslation()
  if (!props.show) return null
  return (
    <p className='text-xs text-amber-600 dark:text-amber-400'>
      {t(
        'This range has more request logs than one view reads; figures cover the newest 200,000.'
      )}
    </p>
  )
}
