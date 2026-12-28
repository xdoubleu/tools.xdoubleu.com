import { Bookmark } from 'lucide-react'
import { Button } from '@/components/ui/button'

type BookmarkButtonProps = { bookmarked: boolean }

/** Saves an item for later, or stops that; it sits in the form of the item. */
export function BookmarkButton({ bookmarked }: BookmarkButtonProps) {
  return (
    <Button
      type="submit"
      name="intent"
      value={bookmarked ? 'unbookmark' : 'bookmark'}
      variant="ghost"
      size="icon"
      aria-label={bookmarked ? 'Remove bookmark' : 'Bookmark'}
      aria-pressed={bookmarked}
      className={bookmarked ? 'text-star' : 'text-muted'}
    >
      <Bookmark aria-hidden className="size-5" fill={bookmarked ? 'currentColor' : 'none'} />
    </Button>
  )
}
