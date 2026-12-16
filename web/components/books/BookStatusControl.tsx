import { useState } from 'react'
import { mutate } from 'swr'
import { useUpdateBookStatus } from '@/hooks/useBooks'
import type { UserBook } from '@/lib/gen/books/v1/library_pb'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { Select } from '@/components/ui/select'
import { FieldError } from '@/components/ui/field-error'
import { BOOK_STATUSES, BUILT_IN_STATUSES } from '@/lib/books/bookShelves'
import { swrKeys } from '@/lib/swrKeys'

interface BookStatusControlProps {
  userBook: UserBook
  /** Every shelf name in the library; custom ones switch the control to a `Select`. */
  knownShelves: string[]
  onSaved?: () => void
}

/** The book's one status control: tabs over the built-in statuses, a select once custom shelves exist. */
export default function BookStatusControl({
  userBook,
  knownShelves,
  onSaved
}: BookStatusControlProps) {
  const [status, setStatus] = useState(userBook.status)
  const [error, setError] = useState<string | null>(null)
  const updateBookStatus = useUpdateBookStatus()

  const customShelves = knownShelves.filter((s) => !BUILT_IN_STATUSES.has(s))
  // A book on a shelf that was since deleted must still show its value.
  if (!BUILT_IN_STATUSES.has(status) && !customShelves.includes(status)) customShelves.push(status)

  const change = async (next: string) => {
    if (next === status) return
    const prev = status
    setStatus(next)
    setError(null)
    try {
      await updateBookStatus({
        bookId: userBook.bookId,
        status: next,
        favourite: userBook.tags.includes('favourite'),
        rating: String(userBook.rating)
      })
      void mutate(swrKeys.books)
      onSaved?.()
    } catch {
      setStatus(prev)
      setError('Failed to update status.')
    }
  }

  return (
    <div className="space-y-1">
      {customShelves.length === 0 ? (
        <SegmentedTabs
          aria-label="Status"
          value={status}
          onChange={(v) => void change(v)}
          options={BOOK_STATUSES}
          className="max-w-full overflow-x-auto"
        />
      ) : (
        <Select
          aria-label="Status"
          value={status}
          onChange={(e) => void change(e.target.value)}
          className="max-w-64"
        >
          {BOOK_STATUSES.map(({ value, label }) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
          {customShelves.map((s) => (
            <option key={s} value={s}>
              {s}
            </option>
          ))}
        </Select>
      )}
      <FieldError>{error}</FieldError>
    </div>
  )
}
