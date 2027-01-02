import { cn } from '@/lib/cn'

interface Bar {
  label: string
  /** One number per kind. */
  values: number[]
  /** The page with what the bar counts. */
  href?: string
}

interface BarListProps {
  'aria-label': string
  /** What the numbers of a bar count, one colour each. One needs no legend. */
  kinds: string[]
  bars: Bar[]
}

const COLOURS = [
  'bg-[rgb(var(--series-1-rgb))]',
  'bg-[rgb(var(--series-2-rgb))]',
  'bg-[rgb(var(--series-3-rgb))]',
  'bg-[rgb(var(--series-4-rgb))]',
  'bg-[rgb(var(--series-5-rgb))]',
  'bg-[rgb(var(--series-6-rgb))]'
]

const sum = (values: number[]) => values.reduce((total, value) => total + value, 0)

const rowClass = 'flex items-center gap-3 rounded-lg px-2 text-sm'

type LegendProps = { kinds: string[] }

function Legend({ kinds }: LegendProps) {
  return (
    <p className="mb-2 flex justify-end gap-4 px-2 text-sm text-muted">
      {kinds.map((kind, i) => (
        <span key={kind} className="inline-flex items-center gap-1.5">
          <span aria-hidden className={cn('size-3 rounded-sm', COLOURS[i])} />
          {kind}
        </span>
      ))}
    </p>
  )
}

type RowProps = { bar: Bar; kinds: string[]; most: number }

function Row({ bar: { label, values, href }, kinds, most }: RowProps) {
  const tip = `${label}: ${kinds.map((kind, i) => `${kind} ${values[i]}`).join(', ')}`
  const row = (
    <>
      <span className="w-16 shrink-0 text-muted">{label}</span>
      <span aria-hidden className="flex h-4 min-w-0 flex-1 gap-0.5">
        {values.map((value, i) => (
          <span
            key={kinds[i]}
            className={cn('h-full rounded-sm', COLOURS[i])}
            style={{ width: `${(value / most) * 100}%` }}
          />
        ))}
      </span>
      <span className="w-14 shrink-0 text-right font-medium tabular-nums">
        {values.length > 2 ? sum(values) : values.join(' + ')}
      </span>
    </>
  )
  if (!href)
    return (
      <span className={cn(rowClass, 'min-h-8')} title={tip}>
        {row}
      </span>
    )
  return (
    <a
      href={href}
      title={tip}
      className={cn(
        rowClass,
        'min-h-11 hover:bg-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent sm:min-h-9'
      )}
    >
      {row}
    </a>
  )
}

/** A bar chart that lies down, so its labels fit on a phone and it needs no script. */
export function BarList({ 'aria-label': label, kinds, bars }: BarListProps) {
  const most = Math.max(1, ...bars.map(({ values }) => sum(values)))
  return (
    <div>
      {kinds.length > 1 && <Legend kinds={kinds} />}
      <ol aria-label={label}>
        {bars.map((bar) => (
          <li key={bar.label}>
            <Row bar={bar} kinds={kinds} most={most} />
          </li>
        ))}
      </ol>
    </div>
  )
}
