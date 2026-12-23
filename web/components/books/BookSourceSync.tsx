import { useState } from 'react'
import { mutate } from 'swr'
import { useBookSources, useApplyBookSource, type SourceSearchOverride } from '@/hooks/useBooks'
import SourceCompare from '@/components/books/SourceCompare'
import { Card } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { swrKeys } from '@/lib/swrKeys'
import { Alert } from '@/components/ui/alert'
import { LoadingState } from '@/components/ui/states'

type BookSourceSyncProps = { bookId: string }

// Admin control to live-fetch and apply an external source to any one book
// (the resync wizard only covers flagged books).
export default function BookSourceSync({ bookId }: BookSourceSyncProps) {
  const [open, setOpen] = useState(false)
  const [override, setOverride] = useState<SourceSearchOverride | undefined>(undefined)
  const { data, isLoading, error: fetchError } = useBookSources(bookId, open, override)
  const applySource = useApplyBookSource()

  async function handleApply(source: string, index: number) {
    await applySource(bookId, source, index, override)
    await mutate(swrKeys.books)
    await mutate(swrKeys.bookSources(bookId, override?.title ?? '', override?.author ?? ''))
    await mutate(swrKeys.bookSourceStats)
  }

  if (!open) {
    return (
      <Button variant="secondary" size="sm" onClick={() => setOpen(true)}>
        Sync metadata source
      </Button>
    )
  }

  return (
    <Card>
      {isLoading && <LoadingState label="sources" />}
      {fetchError && <Alert tone="danger">Failed to fetch sources.</Alert>}
      {data?.proposal && (
        <SourceCompare
          proposal={data.proposal}
          onApply={handleApply}
          applyLabel={() => 'Apply'}
          onSearch={(title, author) => setOverride({ title, author })}
        />
      )}
    </Card>
  )
}
