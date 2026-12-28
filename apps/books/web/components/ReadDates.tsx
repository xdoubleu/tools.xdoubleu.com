import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import { formatDate } from '@/lib/dates'
import type { Book } from '../lib/library'

type DaysProps = { days: string[] }

const Days = ({ days }: DaysProps) =>
  days.map((day) => <Input key={day} type="hidden" name="day" value={day} readOnly />)

type ReadDatesProps = { entry: Book; today: string }

/** The days someone finished the book. Every form sends all of them, with its change. */
export function ReadDates({ entry: { book, finishedAt }, today }: ReadDatesProps) {
  const days = [...new Set(finishedAt.map((at) => at.slice(0, 10)))].sort()
  const fields = { intent: 'finished', book: book.id }
  return (
    <section id="read" className="scroll-mt-4 space-y-2">
      <SectionHeading level="eyebrow" as="h2">
        Finished on
      </SectionHeading>
      <ul className="space-y-1">
        {days.map((day) => (
          <li key={day} className="flex items-center gap-2 text-sm">
            <span>{formatDate(day)}</span>
            <KeepPlaceForm anchor="read" fields={fields}>
              <Days days={days.filter((other) => other !== day)} />
              <Button
                type="submit"
                variant="ghost"
                size="sm"
                aria-label={`Remove ${formatDate(day)}`}
              >
                Remove
              </Button>
            </KeepPlaceForm>
          </li>
        ))}
      </ul>
      <KeepPlaceForm anchor="read" fields={fields} className="flex flex-wrap gap-2">
        <Days days={days} />
        <Input
          type="date"
          name="day"
          aria-label="Another day you finished it"
          max={today}
          defaultValue={today}
          className="min-w-0 flex-1 basis-40 sm:max-w-52"
          required
        />
        <Button type="submit" variant="secondary">
          Add day
        </Button>
      </KeepPlaceForm>
    </section>
  )
}
