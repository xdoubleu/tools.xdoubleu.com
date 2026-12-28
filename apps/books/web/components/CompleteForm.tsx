import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { Select } from '@/components/ui/select'
import type { Book } from '../lib/library'
import { Unfold } from './Unfold'

type CompleteFormProps = { entry: Book }

/** Puts a book among the read ones, with what someone thought of it. */
export function CompleteForm({ entry }: CompleteFormProps) {
  return (
    <Unfold title="Mark as completed…">
      <KeepPlaceForm
        anchor=""
        fields={{ intent: 'status', book: entry.book.id, status: 'read' }}
        className="space-y-3"
      >
        <Field label="Rating" htmlFor={`rating-${entry.id}`}>
          <Select id={`rating-${entry.id}`} name="rating" defaultValue={entry.rating ?? 0}>
            <option value={0}>No rating</option>
            {[5, 4, 3, 2, 1].map((stars) => (
              <option key={stars} value={stars}>
                {'★'.repeat(stars)}
              </option>
            ))}
          </Select>
        </Field>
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
