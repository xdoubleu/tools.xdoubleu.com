import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { ProgressBar } from '@/components/ui/progress-bar'
import { Select } from '@/components/ui/select'
import type { Book } from '../lib/library'
import { modeOf, percentOf, progressText } from '../lib/progress'

type ProgressFormProps = { entry: Book; anchor: string }

/** How far someone is in a book, and a way to say they are further. */
export function ProgressForm({ entry, anchor }: ProgressFormProps) {
  const { book } = entry
  const mode = modeOf(entry)
  const text = progressText(entry)
  return (
    <div className="space-y-2">
      <ProgressBar
        value={percentOf(entry)}
        aria-label={`Progress in ${book.title}`}
        valueText={text}
      />
      <p className="text-sm text-muted">{text}</p>
      <KeepPlaceForm
        anchor={anchor}
        fields={{ intent: 'progress', book: book.id }}
        className="flex flex-wrap items-end gap-2"
      >
        <Field label="I am at" htmlFor={`amount-${entry.id}`} className="w-24">
          <Input
            id={`amount-${entry.id}`}
            name="amount"
            type="number"
            inputMode="numeric"
            min={0}
            max={100000}
            defaultValue={mode === 'percent' ? entry.progressPercent : entry.currentPage}
            required
          />
        </Field>
        <Select name="mode" aria-label="Counted in" defaultValue={mode} className="min-w-0 flex-1">
          <option value="pages">pages</option>
          <option value="percent">percent</option>
        </Select>
        <Button type="submit" variant="secondary">
          Save
        </Button>
      </KeepPlaceForm>
    </div>
  )
}
