import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { shelfChoices, type Book } from '../lib/library'
import { Unfold } from './Unfold'

type ShelfFormProps = { entry: Book; shelves: string[] }

/** Puts the book on another shelf in one tap; what someone thought of it stays. */
export const ShelfForm = ({ entry, shelves }: ShelfFormProps) => {
  const fixed = {
    intent: 'status',
    book: entry.book.id,
    rating: entry.rating ?? 0,
    favourite: entry.tags.includes('favourite') ? 1 : ''
  }
  return (
    <div className="space-y-2">
      <div role="group" aria-label="Shelf" className="flex flex-wrap items-center gap-2">
        <KeepPlaceForm anchor="" fields={fixed} className="flex flex-wrap items-center gap-2">
          {shelfChoices(shelves).map(({ value, label }) => (
            <Button
              key={value}
              type="submit"
              name="status"
              value={value}
              variant={entry.status === value ? 'default' : 'secondary'}
              aria-pressed={entry.status === value}
            >
              {label}
            </Button>
          ))}
        </KeepPlaceForm>
      </div>
      <Unfold title="New shelf…">
        <KeepPlaceForm anchor="" fields={fixed} className="flex flex-wrap items-center gap-2">
          <Input
            name="new-shelf"
            aria-label="Name of a new shelf"
            placeholder="Or a new shelf…"
            maxLength={200}
            required
            className="min-w-0 flex-1 basis-40"
          />
          <Button type="submit" variant="secondary">
            Move
          </Button>
        </KeepPlaceForm>
      </Unfold>
    </div>
  )
}
