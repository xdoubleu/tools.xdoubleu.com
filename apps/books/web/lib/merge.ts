import type { Schemas } from './api.server'
import { BUILT_IN_STATUSES, statusLabel } from './bookShelves'
import type { Book } from './library'

/** What two entries of one book can say differently. */
const FIELDS = [
  { id: 'status', label: 'Shelf', show: ({ status }: Book) => statusLabel(status) },
  { id: 'title', label: 'Title', show: ({ book }: Book) => book.title },
  { id: 'authors', label: 'Authors', show: ({ book }: Book) => book.authors.join(', ') },
  { id: 'isbn13', label: 'ISBN', show: ({ book }: Book) => book.isbn13 ?? '' },
  { id: 'cover', label: 'Cover', show: ({ book }: Book) => (book.cover ? 'Has a cover' : '') },
  { id: 'description', label: 'Description', show: ({ book }: Book) => book.description ?? '' },
  { id: 'pageCount', label: 'Pages', show: ({ book }: Book) => String(book.pageCount ?? '') }
] as const

type FieldId = (typeof FIELDS)[number]['id']

const SHOWN = 80
const short = (value: string) => (value.length > SHOWN ? `${value.slice(0, SHOWN)}…` : value)

/** The fields to choose for, each with what every entry says. */
export const conflictsIn = (books: Book[]) =>
  FIELDS.flatMap(({ id, label, show }) => {
    const values = books.map((one) => ({ book: one.book.id, value: show(one) }))
    if (new Set(values.map(({ value }) => value)).size < 2) return []
    return [
      { id, label, values: values.map(({ book, value }) => ({ book, text: short(value) || '–' })) }
    ]
  })

export type Conflict = ReturnType<typeof conflictsIn>[number]

const RANKS: Record<string, number> = {
  dropped: 0,
  'to-read': 1,
  'currently-reading': 2,
  read: 3
}
const rankOf = ({ status }: Book) =>
  BUILT_IN_STATUSES.has(status) ? RANKS[status] : RANKS.read + 1

/** The shelf that tells most: one of their own, then how far someone got. */
const furthest = (books: Book[]) =>
  books.reduce((best, one) => (rankOf(one) > rankOf(best) ? one : best))

type Choices = Partial<Record<FieldId, string>>

/** Merges entries of one book into the winner, which says what nobody chose otherwise. */
export function mergeOf(books: Book[], winner: Book, choices: Choices = {}): Schemas['MergeBody'] {
  const chosen = (field: FieldId) => books.find(({ book }) => book.id === choices[field])
  const from = (field: FieldId) => (chosen(field) ?? winner).book
  const cover = from('cover').id
  return {
    winner: winner.book.id,
    losers: books.map(({ book }) => book.id).filter((id) => id !== winner.book.id),
    metadata: {
      title: from('title').title,
      authors: from('authors').authors,
      isbn13: from('isbn13').isbn13,
      description: from('description').description,
      pageCount: from('pageCount').pageCount
    },
    ...(cover !== winner.book.id && { coverFrom: cover }),
    status: (chosen('status') ?? furthest(books)).status
  }
}

/** The choices a form sends: per field, the ID of the entry that is right. */
export const choicesIn = (read: (field: string) => string): Choices =>
  Object.fromEntries(FIELDS.map(({ id }) => [id, read(id)]))
