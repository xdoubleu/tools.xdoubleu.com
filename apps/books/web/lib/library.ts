import type { Schemas } from './api.server'
import { BOOK_STATUSES, BUILT_IN_STATUSES, displayTags, statusLabel } from './bookShelves'

export type Book = Schemas['Book']

/** Every book in a library, by shelf. */
export const allBooks = ({ reading, wishlist, finished, shelves }: Schemas['Library']): Book[] => [
  ...reading,
  ...wishlist,
  ...finished,
  ...shelves.flatMap(({ books }) => books)
]

/** The shelves someone made. */
export const ownShelves = ({ shelves }: Schemas['Library']): string[] =>
  shelves.map(({ name }) => name).filter((name) => !BUILT_IN_STATUSES.has(name))

/** The tags someone made, by name. */
export const ownTags = (library: Schemas['Library']): string[] =>
  [...new Set(allBooks(library).flatMap(({ tags }) => displayTags(tags)))].sort()

/** Every shelf a book can be on: ours, then someone's own. */
export const shelfChoices = (shelves: string[]) => [
  ...BOOK_STATUSES,
  ...shelves.map((name) => ({ value: name, label: name }))
]

const SORTS = ['title', 'author', 'pages', 'rating', 'shelf', 'added', 'read'] as const
type Sort = (typeof SORTS)[number]

/** What part of the library a page shows; its address says so. */
export interface View {
  /** `all`, `series`, `favourite`, or the name of a shelf. */
  shelf: string
  tag: string[]
  owned: string[]
  format: string[]
  kobo: string[]
  sort: Sort | ''
  desc: boolean
  table: boolean
  page: number
}

export function readView(params: URLSearchParams): View {
  const read = (key: string) => params.get(key)?.trim() ?? ''
  const readMany = (key: string) => [
    ...new Set(
      params
        .getAll(key)
        .map((value) => value.trim())
        .filter(Boolean)
    )
  ]
  return {
    shelf: read('shelf') || 'all',
    tag: readMany('tag'),
    owned: readMany('owned'),
    format: readMany('format'),
    kobo: readMany('kobo'),
    sort: SORTS.find((sort) => sort === read('sort')) ?? '',
    desc: read('order') === 'desc',
    table: read('as') === 'table',
    page: Math.max(1, Math.floor(Number(read('page'))) || 1)
  }
}

/** An address with only what differs from the usual. */
export function address(path: string, query: Record<string, string | string[]>): string {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    for (const one of Array.isArray(value) ? value : [value]) {
      if (one !== '') params.append(key, one)
    }
  }
  return params.size ? `${path}?${params}` : path
}

export const viewHref = ({ shelf, sort, desc, table, page, ...rest }: View) =>
  address('/library', {
    shelf: shelf === 'all' ? '' : shelf,
    ...rest,
    sort,
    order: desc ? 'desc' : '',
    as: table ? 'table' : '',
    page: page > 1 ? String(page) : ''
  })

const OWNED: Record<string, (tags: string[]) => boolean> = {
  physical: (tags) => tags.includes('own-physical'),
  digital: (tags) => tags.includes('own-digital') || tags.includes('own-bol'),
  store: (tags) => tags.includes('own-bol'),
  none: (tags) => !['own-physical', 'own-digital', 'own-bol'].some((tag) => tags.includes(tag))
}

export const onShelf = (shelf: string) => (book: Book) =>
  shelf === 'all' || (shelf === 'favourite' ? book.tags.includes(shelf) : book.status === shelf)

function matches({ shelf, tag, owned, format, kobo }: View) {
  return (book: Book) =>
    onShelf(shelf)(book) &&
    (tag.length === 0 || tag.some((one) => book.tags.includes(one))) &&
    (owned.length === 0 || owned.some((one) => OWNED[one]?.(book.tags) === true)) &&
    (format.length === 0 || format.some((one) => book.formats.includes(one))) &&
    (kobo.length === 0 || kobo.some((one) => book.tags.includes('kobo-sync') === (one === 'yes')))
}

/** The last time someone finished it; '' for never. */
export const lastRead = ({ finishedAt }: Book): string => [...finishedAt].sort().at(-1) ?? ''

const KEYS: Record<Sort, (book: Book) => string | number> = {
  title: ({ book }) => book.title,
  author: ({ book }) => book.authors[0] ?? '',
  pages: ({ book }) => book.pageCount ?? 0,
  rating: ({ rating }) => rating ?? 0,
  shelf: ({ status }) => statusLabel(status),
  added: ({ addedAt }) => addedAt,
  read: lastRead
}

const compare = (a: string | number, b: string | number) =>
  typeof a === 'number' && typeof b === 'number' ? a - b : String(a).localeCompare(String(b))

const PAGE_SIZE = 24

/** The books a view shows, and whether more follow. */
export function select(books: Book[], view: View) {
  const { sort, desc, page } = view
  const found = books.filter(matches(view))
  if (sort) {
    const key = KEYS[sort]
    found.sort((a, b) => compare(key(a), key(b)) * (desc ? -1 : 1))
  }
  return {
    count: found.length,
    shown: found.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE),
    more: found.length > page * PAGE_SIZE
  }
}
