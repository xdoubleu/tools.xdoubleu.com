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

/** How many books were finished by each day, as a line, and in numbers for who wants those. */
export function FinishesChart({ points, from, to }: FinishesChartProps) {
  const last = points[points.length - 1]
  const most = Math.max(1, last.total)
  const whole = Math.max(1, daysBetween(from, to))
  const x = (day: string) => ((daysBetween(from, day) / whole) * WIDTH).toFixed(2)
  const y = (total: number) => (HEIGHT - (total / most) * HEIGHT).toFixed(2)
  // Steps: nothing is finished between two days.
  const steps = points.map(({ day, total }) => `H${x(day)} V${y(total)}`).join(' ')

  return (
    <figure className="space-y-1 text-xs text-muted">
      <div className="flex gap-2">
        <div aria-hidden className="flex flex-col justify-between text-right tabular-nums">
          <span>{most}</span>
          <span>0</span>
        </div>
        <svg
          role="img"
          aria-label={`${plural(last.total, 'book')} finished by ${formatDate(last.day)}`}
          viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
          preserveAspectRatio="none"
          className="h-48 min-w-0 flex-1 overflow-visible border-y border-border"
        >
          <path
            d={`M0 ${HEIGHT} ${steps} H${WIDTH}`}
            fill="none"
            stroke="rgb(var(--series-1-rgb))"
            strokeWidth={2}
            strokeLinejoin="round"
            vectorEffect="non-scaling-stroke"
          />
        </svg>
      </div>
      <div aria-hidden className="flex justify-between">
        <span>{formatDate(from)}</span>
        <span>{formatDate(to)}</span>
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
