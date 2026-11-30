import {
  SeriesState,
  type Book,
  type GetSeriesResponse,
  type LibraryResponse,
  type SeriesSummary as SeriesSummaryMessage
} from '@/lib/gen/books/v1/library_pb'
import type { SeriesGroup } from '@/lib/books/seriesSections'
import { flattenLibrary } from '@/lib/books/bookShelves'

export interface SeriesSummary {
  name: string
  /** The user's books in the series. */
  owned: number
  read: number
  /** Main-volume count per Hardcover, else `owned`. */
  total: number
}

export interface GroupedSeries extends SeriesSummary {
  group: SeriesGroup
}

const GROUP_BY_STATE: Partial<Record<SeriesState, SeriesGroup>> = {
  [SeriesState.IN_PROGRESS]: 'in-progress',
  [SeriesState.WANTED]: 'wanted',
  [SeriesState.FINISHED]: 'finished',
  [SeriesState.DROPPED]: 'dropped'
}

/** The listed series with the user's read counts from the library; unspecified states are skipped. */
export function groupSeries(
  listed: SeriesSummaryMessage[],
  library: SeriesSummary[]
): GroupedSeries[] {
  const byName = new Map(library.map((s) => [s.name, s]))
  return listed.flatMap((l) => {
    const group = GROUP_BY_STATE[l.state]
    if (!group) return []
    const own = byName.get(l.name)
    const owned = own?.owned ?? 0
    return [{ name: l.name, owned, read: own?.read ?? 0, total: Math.max(l.total, owned), group }]
  })
}

export function seriesHref(name: string): string {
  return `/books/series/${encodeURIComponent(name)}`
}

/** "#4", "#1.5"; empty for an unordered entry. */
export function formatSeriesPosition(position: number | undefined): string {
  return position === undefined ? '' : `#${position}`
}

/** "Discworld #4", or just the name when unordered; empty without a series. */
export function seriesLabel(book: Pick<Book, 'seriesName' | 'seriesPosition'>): string {
  if (!book.seriesName) return ''
  const pos = formatSeriesPosition(book.seriesPosition)
  return pos ? `${book.seriesName} ${pos}` : book.seriesName
}

/** One summary per series in the library, by name. */
export function buildSeriesSummaries(library: LibraryResponse | null | undefined): SeriesSummary[] {
  const byName = new Map<string, SeriesSummary>()
  for (const ub of flattenLibrary(library)) {
    const book = ub.book
    if (!book?.seriesName) continue
    const name = book.seriesName
    const s = byName.get(name) ?? { name, owned: 0, read: 0, total: 0 }
    s.owned++
    if (ub.status === 'read') s.read++
    s.total = Math.max(s.total, book.seriesTotal)
    byName.set(name, s)
  }
  return Array.from(byName.values())
    .map((s) => ({ ...s, total: Math.max(s.total, s.owned) }))
    .sort((a, b) => a.name.localeCompare(b.name))
}

/** The edit form's position: unset without a series or a valid number. */
export function parseSeriesPosition(name: string, raw: string): number | undefined {
  if (!name.trim() || raw.trim() === '') return undefined
  const n = Number(raw)
  return Number.isFinite(n) && n >= 0 ? n : undefined
}

/** "3 of 7 read · 4 in your library · 3 missing". */
export function seriesDescription(series: GetSeriesResponse): string {
  const owned = series.entries.filter((e) => e.userBook).length
  const read = series.entries.filter((e) => e.userBook?.status === 'read').length
  const missing = series.entries.length - owned
  const parts = [`${read} of ${Math.max(series.total, owned)} read`, `${owned} in your library`]
  if (missing > 0) parts.push(`${missing} missing`)
  return parts.join(' · ')
}

const SERIES_STATE_LABELS: Record<SeriesState, string> = {
  [SeriesState.UNSPECIFIED]: '',
  [SeriesState.WANTED]: 'Wanted',
  [SeriesState.IN_PROGRESS]: 'In progress',
  [SeriesState.FINISHED]: 'Finished',
  [SeriesState.DROPPED]: 'Dropped'
}

export function seriesStateLabel(state: SeriesState): string {
  return SERIES_STATE_LABELS[state]
}

/** "5 volumes, next #1"; the count is omitted when unknown. */
export function seriesBacklogLine(series: SeriesSummaryMessage): string {
  const parts: string[] = []
  if (series.total > 0) parts.push(`${series.total} ${series.total === 1 ? 'volume' : 'volumes'}`)
  if (series.next) {
    const pos = formatSeriesPosition(series.next.position)
    parts.push(pos ? `next ${pos}` : `next ${series.next.title}`.trim())
  } else {
    parts.push('all read')
  }
  return parts.join(', ')
}
