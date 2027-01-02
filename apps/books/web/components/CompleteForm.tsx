import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { RadioGroup, RadioGroupButton, RadioGroupItem } from '@/components/ui/radio-group'
import type { Book } from '../lib/library'
import { Unfold } from './Unfold'

type CompleteFormProps = { entry: Book }

const STARS = [1, 2, 3, 4, 5]

/** Puts a book among the read ones, with what someone thought of it. */
export function CompleteForm({ entry }: CompleteFormProps) {
  return (
    <Unfold title="Mark as completed…">
      <KeepPlaceForm
        anchor=""
        fields={{ intent: 'status', book: entry.book.id, status: 'read' }}
        className="space-y-3"
      >
        <RadioGroup
          name="rating"
          defaultValue={String(entry.rating ?? 0)}
          aria-label="Rating"
          className="flex-row flex-wrap items-center gap-1"
        >
          {STARS.map((star) => (
            <RadioGroupButton
              key={star}
              value={String(star)}
              label="★"
              aria-label={`Rate ${star} star${star > 1 ? 's' : ''}`}
              className="min-w-11 flex-none px-2 text-xl leading-none text-border has-checked:border-star has-checked:text-star"
            />
          ))}
          <RadioGroupItem value="0" label="No rating" />
        </RadioGroup>
        <Checkbox
          name="favourite"
          value="1"
          defaultChecked={entry.tags.includes('favourite')}
          label="A favourite"
        />
        <Button type="submit" className="w-full">
          Completed
        </Button>
      </KeepPlaceForm>
    </Unfold>
  )
}
