import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { EmptyState } from '@/components/ui/states'
import { readKept, removeKept, type KeptBook } from '../lib/offlineBooks'

/** The books kept on this device, with a way to read or remove them. */
export default function OfflineBooks() {
  const [books, setBooks] = useState<KeptBook[] | null>(null)
  const [removing, setRemoving] = useState<string | null>(null)

  useEffect(() => {
    setBooks(readKept())
  }, [])

  const remove = async (bookId: string) => {
    setRemoving(bookId)
    try {
      await removeKept(bookId)
      setBooks(readKept())
    } finally {
      setRemoving(null)
    }
  }

  if (books === null) return null
  if (books.length === 0) {
    return (
      <EmptyState placement="inline">
        No books kept on this device yet. Open a book to keep it offline.
      </EmptyState>
    )
  }

  return (
    <ul className="space-y-2">
      {books.map((book) => (
        <li key={book.bookId}>
          <Card padding="sm" className="flex flex-wrap items-center gap-3">
            <div className="min-w-0 flex-1">
              <p className="font-medium wrap-anywhere">{book.title}</p>
              <p className="text-sm text-muted">
                {book.format.toUpperCase()} · kept on this device
              </p>
            </div>
            <div className="flex shrink-0 flex-wrap gap-2">
              <Button asChild variant="secondary">
                <a href={`/${book.entryId}/read`}>Read</a>
              </Button>
              <Button
                type="button"
                variant="secondary"
                onClick={() => void remove(book.bookId)}
                disabled={removing === book.bookId}
              >
                {removing === book.bookId ? 'Removing…' : 'Remove'}
              </Button>
            </div>
          </Card>
        </li>
      ))}
    </ul>
  )
}
