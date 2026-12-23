import { mutate } from 'swr'
import { useBookSeries } from '@/hooks/useBookSeries'
import SeriesEntryRow from '@/components/books/SeriesEntryRow'
import { SectionHeading } from '@/components/ui/section-heading'
import { swrKeys } from '@/lib/swrKeys'

type SeriesVolumesProps = { name: string; bookId: string }

/** The series' other volumes inline on a book page; renders nothing until there are any. */
export default function SeriesVolumes({ name, bookId }: SeriesVolumesProps) {
  const { data } = useBookSeries(name)
  const entries = data?.entries.filter((e) => e.userBook?.book?.id !== bookId) ?? []
  if (entries.length === 0) return null

  const handleAdded = () => {
    void mutate(swrKeys.bookSeries(name))
    void mutate(swrKeys.books)
  }

  return (
    <section aria-label="Other volumes in this series" className="space-y-3">
      <SectionHeading>Other volumes</SectionHeading>
      <ol className="grid grid-cols-1 gap-3 sm:grid-cols-2" data-testid="series-volumes">
        {entries.map((entry, i) => (
          <li key={i} className="h-full">
            <SeriesEntryRow entry={entry} onAdded={handleAdded} />
          </li>
        ))}
      </ol>
    </section>
  )
}
