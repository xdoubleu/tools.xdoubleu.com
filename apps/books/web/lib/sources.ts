import type { Schemas } from './api.server'
import { seriesLabel } from './volumes'

type SourceBook = Schemas['SourceBook']

const LABELS: Record<string, string> = {
  '': 'Our catalogue',
  unicat: 'UniCat',
  hardcover: 'Hardcover',
  wikidata: 'Wikidata'
}

export const sourceLabel = (source: string) => LABELS[source] ?? source

/** Wikidata only knows series, which are compared but not taken over. */
export const canApply = ({ source }: SourceBook) => source !== 'wikidata'

/** What a site says about a book, by the name the API gives a field that differs. */
export const factsOf = (book: SourceBook) =>
  [
    { field: 'title', label: 'Title', value: book.title },
    { field: 'authors', label: 'Authors', value: book.authors.join(', ') },
    { field: 'series', label: 'Series', value: book.series ? seriesLabel(book.series) : '' },
    { field: 'isbn13', label: 'ISBN', value: book.isbn13 ?? '' },
    { field: 'page_count', label: 'Pages', value: String(book.pageCount ?? '') },
    { field: 'description', label: 'Description', value: book.description ?? '' }
  ].filter(({ value }) => value !== '')
