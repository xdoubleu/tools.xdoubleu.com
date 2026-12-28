import type { Schemas } from './api.server'
import { allBooks } from './library'
import { sectionSeries } from './seriesSections'

export const seriesHref = (name: string) => `/series/${encodeURIComponent(name)}`

/** "#4"; '' without a place in the series. */
export const placeLabel = (position?: number) => (position === undefined ? '' : `#${position}`)

/** "Discworld #4". */
export const seriesLabel = ({ name, position }: Schemas['Series']) =>
  `${name} ${placeLabel(position)}`.trim()

/** How many volumes a book holds: more than one for an omnibus. */
function volumesIn(series?: Schemas['Series']): number {
  const { position: from, positionEnd: to } = series ?? {}
  if (from === undefined || to === undefined || to <= from) return 1
  return Math.floor(to) - Math.ceil(from) + 1
}

const count = <T>(items: T[], size: (item: T) => number) =>
  items.reduce((total, item) => total + size(item), 0)

/** "1 book", "2 books". */
export const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

/** "3 of 7 read · 4 in your library · 3 missing". */
export function seriesDescription({ volumes, total = 0 }: Schemas['WholeSeries']): string {
  const own = volumes.flatMap(({ book }) => (book ? [book] : []))
  const owned = count(own, ({ book }) => volumesIn(book.series))
  const read = count(own, (one) => (one.status === 'read' ? volumesIn(one.book.series) : 0))
  const missing = volumes.filter(({ book, coveredBy }) => !book && !coveredBy).length
  return [
    `${read} of ${Math.max(total, owned)} read`,
    `${owned} in your library`,
    ...(missing > 0 ? [`${missing} missing`] : [])
  ].join(' · ')
}

/** One book without a place: a name over loose books, not a series to read. */
export const isLone = ({ volumes }: Schemas['WholeSeries']) =>
  volumes.length === 1 && volumes[0].position === undefined

const COVERS = 3

/** A series in the list, with what the library has of it. */
function inLibrary(library: Schemas['Library']) {
  const books = allBooks(library)
  return (summary: Schemas['SeriesSummary']) => {
    const own = books
      .filter(({ book }) => book.series?.name === summary.name)
      .sort((a, b) => (a.book.series?.position ?? Infinity) - (b.book.series?.position ?? Infinity))
    const owned = count(own, ({ book }) => volumesIn(book.series))
    return {
      ...summary,
      read: count(own, (one) => (one.status === 'read' ? volumesIn(one.book.series) : 0)),
      total: Math.max(summary.total ?? 0, owned),
      covers: own.slice(0, COVERS).map(({ book: { id, title, cover } }) => ({ id, title, cover }))
    }
  }
}

export type ListedSeries = ReturnType<ReturnType<typeof inLibrary>>

/** The series someone reads, by how far they are; a publisher's line of books isn't one. */
export const seriesSections = (listed: Schemas['SeriesSummary'][], library: Schemas['Library']) =>
  sectionSeries(
    listed.map(inLibrary(library)).flatMap((series) => {
      const { state } = series
      return state === 'not-a-series' ? [] : [{ ...series, group: state }]
    })
  )
