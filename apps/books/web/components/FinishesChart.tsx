import { useState } from 'react'
import { formatDate } from '@/lib/dates'
import { plural } from '../lib/volumes'

type Point = { day: string; total: number }
type FinishesChartProps = { points: Point[]; from: string; to: string }

const WIDTH = 100
const HEIGHT = 40

const daysBetween = (from: string, to: string) =>
  Temporal.PlainDate.from(from).until(to, { largestUnit: 'days' }).days

/** Months, each with the total at its end. */
const monthEnds = (points: Point[]) =>
  points.filter(({ day }, i) => points[i + 1]?.day.slice(0, 7) !== day.slice(0, 7))

/** Spread across the range, with both ends included. */
const axisTicks = (from: string, to: string) => {
  const start = Temporal.PlainDate.from(from)
  const end = Temporal.PlainDate.from(to)
  const days = Math.max(0, start.until(end, { largestUnit: 'days' }).days)
  if (days === 0) return [start.toString()]
  const count = days >= 90 ? 4 : days >= 30 ? 3 : 2
  return Array.from({ length: count }, (_, i) =>
    start.add({ days: Math.round((days * i) / (count - 1)) }).toString()
  )
}

/** How many books were finished by each day, as a line, and in numbers for who wants those. */
export function FinishesChart({ points, from, to }: FinishesChartProps) {
  const [active, setActive] = useState<Point | null>(null)
  const last = points[points.length - 1]
  const most = Math.max(1, last.total)
  const whole = Math.max(1, daysBetween(from, to))
  const x = (day: string) => ((daysBetween(from, day) / whole) * WIDTH).toFixed(2)
  const y = (total: number) => (HEIGHT - (total / most) * HEIGHT).toFixed(2)
  // Steps: nothing is finished between two days.
  const steps = points.map(({ day, total }) => `H${x(day)} V${y(total)}`).join(' ')
  const ticks = axisTicks(from, to)

  return (
    <figure className="space-y-1 text-xs text-muted">
      <div className="relative flex gap-2">
        <div aria-hidden className="flex flex-col justify-between text-right tabular-nums">
          <span>{most}</span>
          <span>0</span>
        </div>
        <div className="relative min-w-0 flex-1">
          <svg
            role="img"
            aria-label={`${plural(last.total, 'book')} finished by ${formatDate(last.day)}`}
            viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
            preserveAspectRatio="none"
            className="h-48 min-w-0 flex-1 overflow-visible border-y border-border"
          >
            <g aria-hidden data-chart-grid>
              {[0.25, 0.5, 0.75].map((fraction) => (
                <line
                  key={`h-${fraction}`}
                  x1={0}
                  x2={WIDTH}
                  y1={HEIGHT * fraction}
                  y2={HEIGHT * fraction}
                  stroke="var(--color-border)"
                  strokeDasharray="1 2"
                  vectorEffect="non-scaling-stroke"
                />
              ))}
              {ticks.slice(1, -1).map((day) => (
                <line
                  key={`v-${day}`}
                  x1={x(day)}
                  x2={x(day)}
                  y1={0}
                  y2={HEIGHT}
                  stroke="var(--color-border)"
                  strokeDasharray="1 2"
                  vectorEffect="non-scaling-stroke"
                />
              ))}
            </g>
            <path
              d={`M0 ${HEIGHT} ${steps} H${WIDTH}`}
              fill="none"
              stroke="rgb(var(--series-1-rgb))"
              strokeWidth={2}
              strokeLinejoin="round"
              vectorEffect="non-scaling-stroke"
            />
            {points.map((point) => {
              const shown = active?.day === point.day
              const label = `${plural(point.total, 'book')} finished by ${formatDate(point.day)}`
              return (
                <g
                  key={point.day}
                  tabIndex={0}
                  role="img"
                  aria-label={label}
                  className="cursor-pointer outline-none"
                  onMouseEnter={() => setActive(point)}
                  onMouseLeave={() => setActive(null)}
                  onFocus={() => setActive(point)}
                  onBlur={() => setActive(null)}
                  onClick={() => setActive(point)}
                >
                  <circle
                    cx={x(point.day)}
                    cy={y(point.total)}
                    r={shown ? 2 : 1.2}
                    fill="rgb(var(--series-1-rgb))"
                  />
                </g>
              )
            })}
          </svg>
          {active && (
            <span
              role="status"
              data-chart-tooltip
              className="pointer-events-none absolute right-1 top-1 rounded-lg bg-hover px-2 py-1 text-xs text-fg"
            >
              {`${plural(active.total, 'book')} finished by ${formatDate(active.day)}`}
            </span>
          )}
        </div>
      </div>
      <div className="flex justify-between gap-2 pl-6 tabular-nums" data-chart-dates>
        {ticks.map((day) => (
          <span key={day}>{formatDate(day)}</span>
        ))}
      </div>
      <details>
        <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium">
          In numbers
        </summary>
        <dl className="grid max-w-xs grid-cols-2 gap-y-1 text-sm">
          {monthEnds(points).map(({ day, total }) => (
            <div key={day} className="contents">
              <dt>{formatDate(day)}</dt>
              <dd className="text-right tabular-nums text-fg">{total}</dd>
            </div>
          ))}
        </dl>
      </details>
    </figure>
  )
}
