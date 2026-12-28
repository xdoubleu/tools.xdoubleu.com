import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { Book } from '../lib/library'
import { StatusSelect } from './StatusSelect'

type ShelfFormProps = { entry: Book; shelves: string[] }

/** Puts the book on another shelf; what someone thought of it stays. */
export const ShelfForm = ({ entry, shelves }: ShelfFormProps) => (
  <KeepPlaceForm
    anchor=""
    fields={{
      intent: 'status',
      book: entry.book.id,
      rating: entry.rating ?? 0,
      favourite: entry.tags.includes('favourite') ? 1 : ''
    }}
    className="flex flex-wrap items-center gap-2"
  >
    <StatusSelect
      shelves={shelves}
      name="status"
      aria-label="Shelf"
      defaultValue={entry.status}
      className="min-w-0 flex-1 basis-40 sm:max-w-52"
    />
    <Input
      name="new-shelf"
      aria-label="Name of a new shelf, to use instead"
      placeholder="Or a new shelf…"
      maxLength={200}
      className="min-w-0 flex-1 basis-40 sm:max-w-52"
    />
    <Button type="submit" variant="secondary">
      Move
    </Button>
  </KeepPlaceForm>
)
