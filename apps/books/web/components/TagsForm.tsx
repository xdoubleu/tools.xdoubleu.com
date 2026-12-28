import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import { displayTags } from '../lib/bookShelves'
import type { Book } from '../lib/library'

type TagsFormProps = { entry: Book; known: string[] }

export function TagsForm({ entry: { book, tags }, known }: TagsFormProps) {
  const own = displayTags(tags)
  return (
    <section id="tags" className="scroll-mt-4 space-y-2">
      <SectionHeading level="eyebrow" as="h2">
        Tags
      </SectionHeading>
      {own.length > 0 && (
        <KeepPlaceForm
          anchor="tags"
          fields={{ intent: 'untag', book: book.id }}
          className="flex flex-wrap gap-2"
        >
          {own.map((tag) => (
            <Button
              key={tag}
              type="submit"
              name="tag"
              value={tag}
              variant="secondary"
              aria-label={`Remove tag ${tag}`}
            >
              {tag} <span aria-hidden>×</span>
            </Button>
          ))}
        </KeepPlaceForm>
      )}
      <KeepPlaceForm anchor="tags" fields={{ intent: 'tag', book: book.id }} className="flex gap-2">
        <Input
          name="tag"
          list="known-tags"
          aria-label="New tag"
          placeholder="New tag…"
          maxLength={200}
          autoComplete="off"
          required
          className="max-w-60"
        />
        <datalist id="known-tags">
          {known
            .filter((tag) => !own.includes(tag))
            .map((tag) => (
              <option key={tag} value={tag} />
            ))}
        </datalist>
        <Button type="submit" variant="secondary">
          Add
        </Button>
      </KeepPlaceForm>
    </section>
  )
}
