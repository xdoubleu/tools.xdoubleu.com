import { Badge } from '@/components/ui/badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow
} from '@/components/ui/table'
import { formatDate } from '@/lib/dates'
import { displayTags, statusLabel } from '../lib/bookShelves'
import { lastRead, viewHref, type Book, type View } from '../lib/library'
import { progressText } from '../lib/progress'

const OWNED: Record<string, string> = {
  'own-physical': 'Printed',
  'own-digital': 'Digital',
  'own-bol': 'Kobo store'
}

const COLUMNS = [
  { label: 'Title', sort: 'title' },
  { label: 'Author', sort: 'author' },
  { label: 'Pages', sort: 'pages' },
  { label: 'Files' },
  { label: 'ISBN' },
  { label: 'Rating', sort: 'rating' },
  { label: 'Owned' },
  { label: 'Progress' },
  { label: 'Shelf', sort: 'shelf' },
  { label: 'Tags' },
  { label: 'Added', sort: 'added' },
  { label: 'Read', sort: 'read' }
] as const

type BookTableProps = { books: Book[]; view: View }

/** The library as a table; a column's name sorts by it, and again turns that around. */
export function BookTable({ books, view }: BookTableProps) {
  return (
    <Table className="whitespace-nowrap">
      <TableHeader>
        <TableRow>
          {COLUMNS.map((column) => {
            if (!('sort' in column)) return <TableHead key={column.label}>{column.label}</TableHead>
            const { label, sort } = column
            const active = view.sort === sort
            const direction = view.desc ? 'descending' : 'ascending'
            return (
              <TableHead key={label} aria-sort={active ? direction : undefined}>
                <a
                  href={viewHref({ ...view, sort, desc: active && !view.desc, page: 1 })}
                  className="inline-flex min-h-11 items-center gap-1 hover:text-fg"
                >
                  {label}
                  {active && <span aria-hidden>{view.desc ? '↓' : '↑'}</span>}
                </a>
              </TableHead>
            )
          })}
        </TableRow>
      </TableHeader>
      <TableBody>
        {books.map((entry) => (
          <BookRow key={entry.id} entry={entry} />
        ))}
      </TableBody>
    </Table>
  )
}

type BookRowProps = { entry: Book }

function BookRow({ entry }: BookRowProps) {
  const { id, book, status, rating, tags, formats, addedAt } = entry
  const read = lastRead(entry)
  return (
    <TableRow>
      <TableCell className="min-w-48 whitespace-normal">
        <a href={`/${id}`} className="inline-flex min-h-11 items-center font-medium underline">
          {book.title}
        </a>
      </TableCell>
      <TableCell>{book.authors.join(', ')}</TableCell>
      <TableCell className="tabular-nums">{book.pageCount}</TableCell>
      <TableCell>{formats.map((format) => format.toUpperCase()).join(', ')}</TableCell>
      <TableCell>{book.isbn13}</TableCell>
      <TableCell>
        {[rating && `${rating} ★`, tags.includes('favourite') && '♥'].filter(Boolean).join(' ')}
      </TableCell>
      <TableCell>{tags.flatMap((tag) => OWNED[tag] ?? []).join(', ')}</TableCell>
      <TableCell>{status === 'currently-reading' && progressText(entry)}</TableCell>
      <TableCell>
        <Badge variant="secondary">{statusLabel(status)}</Badge>
      </TableCell>
      <TableCell>{displayTags(tags).join(', ')}</TableCell>
      <TableCell>{formatDate(addedAt)}</TableCell>
      <TableCell>{read && formatDate(read)}</TableCell>
    </TableRow>
  )
}
