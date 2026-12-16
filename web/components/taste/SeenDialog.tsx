import { useState } from 'react'
import type { Recommendation } from '@/lib/gen/taste/v1/taste_pb'
import { Checkbox } from '@/components/ui/checkbox'
import { ConfirmDialog } from '@/components/ui/dialog'
import { RatingStars } from '@/components/ui/rating-stars'

interface SeenDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  pick: Recommendation
  pending: boolean
  /** rating is 1-5, or 0 when unrated. */
  onConfirm: (rating: number, unknownDate: boolean) => void
}

/** Logs a pick as read or watched in its own app, with a rating. */
export default function SeenDialog({
  open,
  onOpenChange,
  pick,
  pending,
  onConfirm
}: SeenDialogProps) {
  const [rating, setRating] = useState(0)
  const [longAgo, setLongAgo] = useState(false)
  const book = pick.domain === 'books'
  const series = pick.domain === 'series'

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={book ? `Mark ${pick.title} as read` : `Mark ${pick.title} as watched`}
      description={
        book
          ? 'It moves to your read shelf, and the pick leaves your recommendations.'
          : 'It lands in your watched list, and the pick leaves your recommendations.'
      }
      confirmLabel="Save"
      pendingLabel="Saving…"
      pending={pending}
      onConfirm={() => onConfirm(rating, series && longAgo)}
    >
      <div className="mt-4 space-y-3">
        <RatingStars value={rating} onChange={setRating} disabled={pending} size="md" />
        {series && (
          <Checkbox
            id={`taste-seen-long-ago-${pick.id}`}
            label="A while ago, not today"
            checked={longAgo}
            disabled={pending}
            onChange={(e) => setLongAgo(e.target.checked)}
          />
        )}
      </div>
    </ConfirmDialog>
  )
}
