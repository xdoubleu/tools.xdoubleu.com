import { Badge } from '@/components/ui/badge'
import { useStoredBookIds } from '../hooks/useOfflineBooks'

type OfflineBookBadgeProps = { bookId: string }

/** Marks a book whose file is stored on this device for offline reading. */
export default function OfflineBookBadge({ bookId }: OfflineBookBadgeProps) {
  if (!useStoredBookIds().has(bookId)) return null
  return <Badge variant="success">Available offline</Badge>
}
