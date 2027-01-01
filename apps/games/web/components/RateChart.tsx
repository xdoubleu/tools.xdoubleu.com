import { formatDate } from '@/lib/dates'
import { formatPercent } from '@/lib/format'
import type { Schemas } from '../lib/api.server'

type RateChartProps = { rates: Schemas['Rate'][] }

const WIDTH = 100
const HEIGHT = 40

/** The last day of each month, and today: enough to read the line by. */
const monthEnds = (rates: Schemas['Rate'][]) =>
  rates.filter(({ day }, i) => rates[i + 1]?.day.slice(0, 7) !== day.slice(0, 7))

/** The average completion over time, as a line, and in numbers for who wants those. */
export function RateChart({ rates }: RateChartProps) {
  const [first, last] = [rates[0], rates[rates.length - 1]]
  const values = rates.map(({ rate }) => rate)
  const [low, high] = [Math.floor(Math.min(...values)), Math.ceil(Math.max(...values))]
  const x = (i: number) => (i / Math.max(1, rates.length - 1)) * WIDTH
  const y = (rate: number) => HEIGHT - ((rate - low) / Math.max(1, high - low)) * HEIGHT
  const line = values.map((rate, i) => `${x(i).toFixed(2)},${y(rate).toFixed(2)}`).join(' ')

  const ticks = monthEnds(rates)
  const tickIndex = (day: string) => rates.findIndex((rate) => rate.day === day)
  return (
    <figure className="space-y-1 text-xs text-muted">
      <div className="flex gap-2">
        <div aria-hidden className="flex flex-col justify-between text-right tabular-nums">
          <span>{formatPercent(high)}</span>
          <span>{formatPercent((high + low) / 2)}</span>
          <span>{formatPercent(low)}</span>
        </div>
        <svg
          role="img"
          aria-label={`From ${formatPercent(first.rate)} on ${formatDate(first.day)} to ${formatPercent(last.rate)} on ${formatDate(last.day)}`}
          viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
          preserveAspectRatio="none"
          className="h-48 min-w-0 flex-1 overflow-visible border-y border-border"
        >
          <line
            x1={0}
            x2={WIDTH}
            y1={HEIGHT / 2}
            y2={HEIGHT / 2}
            stroke="currentColor"
            strokeWidth={1}
            strokeDasharray="2 2"
            vectorEffect="non-scaling-stroke"
            opacity={0.5}
          />
          {ticks.map(({ day }) => (
            <line
              key={day}
              x1={x(tickIndex(day))}
              x2={x(tickIndex(day))}
              y1={0}
              y2={HEIGHT}
              stroke="currentColor"
              strokeWidth={1}
              strokeDasharray="2 2"
              vectorEffect="non-scaling-stroke"
              opacity={0.3}
            />
          ))}
          <polyline
            points={line}
            fill="none"
            stroke="rgb(var(--series-1-rgb))"
            strokeWidth={2}
            strokeLinejoin="round"
            vectorEffect="non-scaling-stroke"
          />
          {ticks.map(({ day, rate }) => (
            <circle
              key={day}
              cx={x(tickIndex(day))}
              cy={y(rate)}
              r={1.5}
              fill="rgb(var(--series-1-rgb))"
            >
              <title>{`${formatDate(day)}: ${formatPercent(rate)}`}</title>
            </circle>
          ))}
        </svg>
      </div>
      <div aria-hidden className="flex flex-wrap justify-between gap-x-2">
        {ticks.map(({ day }) => (
          <span key={day}>{formatDate(day)}</span>
        ))}
      </div>
      <details>
        <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium">
          In numbers
        </summary>
        <dl className="grid max-w-xs grid-cols-2 gap-y-1 text-sm">
          {monthEnds(rates).map(({ day, rate }) => (
            <div key={day} className="contents">
              <dt>{formatDate(day)}</dt>
              <dd className="text-right tabular-nums text-fg">{formatPercent(rate)}</dd>
            </div>
          ))}
        </dl>
      </details>
    </figure>
  )
}
