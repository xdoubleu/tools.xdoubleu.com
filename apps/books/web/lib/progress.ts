import type { Book } from './library'

export type Mode = 'pages' | 'percent'

const owns = (tags: string[], ...kinds: string[]) => kinds.some((kind) => tags.includes(kind))

/** How someone counts in a book: as before, else in pages if it is printed. */
export function modeOf({ progressMode, tags }: Book): Mode {
  if (progressMode) return progressMode === 'percent' ? 'percent' : 'pages'
  const onlyDigital = owns(tags, 'own-digital', 'own-bol') && !owns(tags, 'own-physical')
  return onlyDigital ? 'percent' : 'pages'
}

/** The pages of someone's own copy, else of the book; 0 when unknown. */
const pagesOf = ({ physicalPageCount, book }: Book) => physicalPageCount || book.pageCount || 0

/** From 0 to 100. */
export function percentOf(book: Book): number {
  const pages = pagesOf(book)
  const share = pages > 0 ? (book.currentPage / pages) * 100 : 0
  const percent = modeOf(book) === 'percent' ? book.progressPercent : share
  return Math.round(Math.min(100, Math.max(0, percent)))
}

/** "120 of 300 pages", or "40%". */
export function progressText(book: Book): string {
  if (modeOf(book) === 'percent') return `${percentOf(book)}%`
  const pages = pagesOf(book)
  return pages > 0 ? `${book.currentPage} of ${pages} pages` : `Page ${book.currentPage}`
}

type Point = { day: string; total: number }

/** How many books someone had finished in a year by each day they finished one. */
export function finishesIn(year: string, books: Book[]): Point[] {
  const days = books
    .flatMap(({ finishedAt }) => finishedAt.map((at) => at.slice(0, 10)))
    .filter((day) => day.startsWith(year))
    .sort()
  return [...new Set(days)].map((day) => ({ day, total: days.lastIndexOf(day) + 1 }))
}
