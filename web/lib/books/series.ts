import {
  SeriesState,
  type Book,
  type GetSeriesResponse,
  type LibraryResponse,
  type NextSeriesVolume,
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
    const volumes = volumeCount(book)
    s.owned += volumes
    if (ub.status === 'read') s.read += volumes
    s.total = Math.max(s.total, book.seriesTotal)
    byName.set(name, s)
  }
  return Array.from(byName.values())
    .map((s) => ({ ...s, total: Math.max(s.total, s.owned) }))
    .sort((a, b) => a.name.localeCompare(b.name))
}

export interface SeriesProgress extends SeriesSummary {
  /** Unset when every known volume is read. */
  next?: NextSeriesVolume
}

/**
 * In-progress series with their read counts and next volume; dropped,
 * finished and merely wanted series are left out.
 */
export function inProgressSeries(
  library: LibraryResponse | null | undefined,
  listed: SeriesSummaryMessage[] | undefined
): SeriesProgress[] {
  const local = new Map(buildSeriesSummaries(library).map((s) => [s.name, s]))
  const out: SeriesProgress[] = []
  for (const s of listed ?? []) {
    if (s.state !== SeriesState.IN_PROGRESS) continue
    const mine = local.get(s.name)
    const owned = mine?.owned ?? 0
    out.push({
      name: s.name,
      owned,
      read: mine?.read ?? 0,
      total: Math.max(s.total, owned),
      next: s.next
    })
  }
  return out.sort((a, b) => a.name.localeCompare(b.name))
}

function lastActivity(library: LibraryResponse | null | undefined, name: string): number {
  let latest = 0
  for (const ub of flattenLibrary(library)) {
    if (ub.book?.seriesName !== name) continue
    const t = Date.parse(ub.updatedAt)
    if (t > latest) latest = t
  }
  return latest
}

function isNextVolume(
  book: Pick<Book, 'title' | 'seriesName' | 'seriesPosition'>,
  series: SeriesSummaryMessage
): boolean {
  if (!series.next || book.seriesName !== series.name) return false
  if (series.next.position !== undefined && book.seriesPosition !== undefined) {
    return series.next.position === book.seriesPosition
  }
  return series.next.title === book.title
}

/**
 * The in-progress series to point at instead of `book`: the one with the
 * latest activity, unless `book` is some in-progress series' next volume.
 * Dropped, finished and wanted series never qualify.
 */
export function seriesNudge(
  library: LibraryResponse | null | undefined,
  listed: SeriesSummaryMessage[] | undefined,
  book: Pick<Book, 'title' | 'seriesName' | 'seriesPosition'>
): SeriesSummaryMessage | undefined {
  const open = (listed ?? []).filter((s) => s.state === SeriesState.IN_PROGRESS && s.next)
  if (open.some((s) => isNextVolume(book, s))) return undefined
  let best: SeriesSummaryMessage | undefined
  let bestAt = -1
  for (const s of open) {
    const at = lastActivity(library, s.name)
    if (at > bestAt) {
      best = s
      bestAt = at
    }
  }
  return best
}

/** "#4 Mort", or "Mort" when unordered. */
export function nextVolumeLabel(next: NextSeriesVolume): string {
  const pos = formatSeriesPosition(next.position)
  return pos ? `${pos} ${next.title}` : next.title
}

/** The edit form's position: unset without a series or a valid number. */
export function parseSeriesPosition(name: string, raw: string): number | undefined {
  if (!name.trim() || raw.trim() === '') return undefined
  const n = Number(raw)
  return Number.isFinite(n) && n >= 0 ? n : undefined
}

/** The edit form's last covered volume: unset without a position or when not past it. */
export function parseSeriesPositionEnd(
  name: string,
  rawPosition: string,
  rawEnd: string
): number | undefined {
  const position = parseSeriesPosition(name, rawPosition)
  if (position === undefined || rawEnd.trim() === '') return undefined
  const end = Number(rawEnd)
  return Number.isFinite(end) && end > position ? end : undefined
}

/** How many volumes a book covers: 1, or the whole volumes of its omnibus range. */
export function volumeCount(book: Pick<Book, 'seriesPosition' | 'seriesPositionEnd'>): number {
  const { seriesPosition: from, seriesPositionEnd: to } = book
  if (from === undefined || to === undefined || to <= from) return 1
  return Math.floor(to) - Math.ceil(from) + 1
}

/** "3 of 7 read · 4 in your library · 3 missing". */
export function seriesDescription(series: GetSeriesResponse): string {
  const volumes = (e: GetSeriesResponse['entries'][number]) =>
    e.userBook?.book ? volumeCount(e.userBook.book) : 1
  const owned = series.entries.reduce((n, e) => n + (e.userBook ? volumes(e) : 0), 0)
  const read = series.entries.reduce(
    (n, e) => n + (e.userBook?.status === 'read' ? volumes(e) : 0),
    0
  )
  const missing = series.entries.filter((e) => !e.userBook && !e.coveredBy).length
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
