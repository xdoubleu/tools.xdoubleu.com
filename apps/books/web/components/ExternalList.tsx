import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { Input } from '@/components/ui/input'
import { ItemCard } from '@/components/ui/item-card'
import type { Schemas } from '../lib/api.server'
import { providerLabel } from '../lib/bookShelves'
import { seriesLabel } from '../lib/volumes'
import { Cover } from './Cover'
import { StatusSelect } from './StatusSelect'

type External = Schemas['ExternalBook']

type HiddenBookProps = { book: External }

/** What a form sends to add this book as it was found. */
function HiddenBook({ book }: HiddenBookProps) {
  const { series } = book
  const fields = {
    provider: book.provider,
    title: book.title,
    author: book.authors.join(', '),
    isbn13: book.isbn13,
    'cover-url': book.coverUrl,
    description: book.description,
    series: series?.name,
    position: series?.position,
    'position-end': series?.positionEnd,
    total: series?.total
  }
  return Object.entries(fields).flatMap(([name, value]) =>
    value === undefined ? [] : <Input key={name} type="hidden" name={name} value={value} readOnly />
  )
}

type AddFormProps = { book: External; shelves: string[] }

/** Adds a found book to a shelf. */
export const AddForm = ({ book, shelves }: AddFormProps) => (
  <form method="post" action="/add" className="flex w-full gap-2">
    <HiddenBook book={book} />
    <StatusSelect
      shelves={shelves}
      name="status"
      aria-label={`Shelf for ${book.title}`}
      className="min-w-0 flex-1"
    />
    <Button type="submit">Add</Button>
  </form>
)

type ExternalListProps = { found: External[]; shelves: string[] }

/** Books that other sites know, to add to the library. */
export const ExternalList = ({ found, shelves }: ExternalListProps) => (
  <CollectionGrid columns={2}>
    {found.map((book, i) => (
      <ItemCard
        key={i}
        href={book.isbn13 && `/external/${book.provider}/${book.isbn13}`}
        title={book.title}
        artwork={<Cover title={book.title} src={book.coverUrl} />}
        meta={
          <>
            <span className="block truncate">{book.authors.join(', ')}</span>
            {book.series && <span className="block truncate">{seriesLabel(book.series)}</span>}
            <span className="block truncate text-xs">{providerLabel(book.provider)}</span>
          </>
        }
        actions={<AddForm book={book} shelves={shelves} />}
      />
    ))}
  </CollectionGrid>
)
