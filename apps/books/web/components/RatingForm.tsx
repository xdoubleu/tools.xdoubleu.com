import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import { cn } from '@/lib/cn'
import type { Book } from '../lib/library'

const FAVOURITE = 'favourite'

type RatingFormProps = { entry: Book }

/** Stars and a heart for a book that was read; pressing the current one takes it away. */
export function RatingForm({ entry: { book, status, rating = 0, tags } }: RatingFormProps) {
  const favourite = tags.includes(FAVOURITE)
  const fields = { intent: 'status', book: book.id, status }
  return (
    <section id="rating" className="scroll-mt-4 space-y-1">
      <SectionHeading level="eyebrow" as="h2">
        Rating
      </SectionHeading>
      <div className="flex flex-wrap items-center gap-3">
        <KeepPlaceForm anchor="rating" fields={fields} className="flex items-center">
          {favourite && <Input type="hidden" name={FAVOURITE} value="1" readOnly />}
          {[1, 2, 3, 4, 5].map((star) => (
            <Button
              key={star}
              type="submit"
              name="rating"
              value={star === rating ? 0 : star}
              variant="ghost"
              size="iconSm"
              aria-label={
                star === rating ? 'Remove the rating' : `Rate ${star} star${star > 1 ? 's' : ''}`
              }
              className={cn(
                'text-xl leading-none hover:bg-transparent hover:text-star sm:text-lg',
                star <= rating ? 'text-star' : 'text-border'
              )}
            >
              ★
            </Button>
          ))}
        </KeepPlaceForm>
        <KeepPlaceForm anchor="rating" fields={{ ...fields, rating }}>
          <Button
            type="submit"
            name={FAVOURITE}
            value={favourite ? '' : '1'}
            variant="ghost"
            size="icon"
            aria-label={favourite ? 'Remove from favourites' : 'Add to favourites'}
            className={cn('text-lg leading-none', favourite ? 'text-star' : 'text-muted')}
          >
            {favourite ? '♥' : '♡'}
          </Button>
        </KeepPlaceForm>
      </div>
    </section>
  )
}
