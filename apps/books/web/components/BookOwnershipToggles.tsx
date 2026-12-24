import { useId, useState } from 'react'
import { mutate } from 'swr'
import { useSetBookTag } from '../hooks/useBooks'
import type { UserBook } from '@/lib/gen/books/v1/library_pb'
import { Label } from '@/components/ui/label'
import { swrKeys } from '@/lib/swrKeys'
import { TogglePill } from '@/components/ui/toggle-pill'

interface BookOwnershipTogglesProps {
  userBook: UserBook
  onSaved?: () => void
  /** Hide the "Ownership" label — used in the library table where the column header already says it. */
  hideLabel?: boolean
}

type DetectedPillProps = { label: string }

/** Same look as an active `TogglePill`, but not pressable: set by an owned file or a store sync. */
function DetectedPill({ label }: DetectedPillProps) {
  return (
    <span className="inline-flex h-11 min-w-11 cursor-default items-center justify-center gap-1.5 rounded-xl border border-dashed border-accent bg-accent/10 px-3 text-sm font-medium text-accent sm:h-9 sm:min-w-9">
      <span aria-hidden>✓</span>
      {label}
    </span>
  )
}

export default function BookOwnershipToggles({
  userBook,
  onSaved,
  hideLabel
}: BookOwnershipTogglesProps) {
  const [ownPhysical, setOwnPhysical] = useState(userBook.tags.includes('own-physical'))
  const setBookTag = useSetBookTag()
  const labelId = useId()

  const togglePhysical = async () => {
    const current = ownPhysical
    setOwnPhysical(!current)
    try {
      await setBookTag(userBook.bookId, 'own-physical', !current)
      mutate(swrKeys.books)
      onSaved?.()
    } catch {
      setOwnPhysical(current)
    }
  }

  // Set by the Kobo store sync only, so it's shown but not toggleable.
  const ownKoboStore = userBook.tags.includes('own-bol')

  const hasPdf = userBook.formats.includes('pdf')
  const hasEpub = userBook.formats.includes('epub')

  return (
    <div
      role="group"
      aria-labelledby={hideLabel ? undefined : labelId}
      aria-label={hideLabel ? 'Ownership' : undefined}
      className="space-y-1.5"
    >
      {!hideLabel && (
        <Label id={labelId} className="text-xs font-semibold text-muted uppercase tracking-wide">
          Ownership
        </Label>
      )}
      <div className="flex items-center gap-1.5 flex-wrap">
        <TogglePill label="Physical" active={ownPhysical} onClick={togglePhysical} />
        {ownKoboStore && <DetectedPill label="Kobo store" />}
        {hasPdf && <DetectedPill label="PDF" />}
        {hasEpub && <DetectedPill label="EPUB" />}
      </div>
      {!hideLabel && (
        <p className="text-xs text-muted">
          Physical is yours to toggle; the rest are detected automatically.
        </p>
      )}
    </div>
  )
}
