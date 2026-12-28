import { Button } from '@/components/ui/button'
import { SectionHeading } from '@/components/ui/section-heading'
import { cn } from '@/lib/cn'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'

type RatingFormProps = { rating: number }

/** Five stars to rate a title; pressing the current one takes the rating away. */
export function RatingForm({ rating }: RatingFormProps) {
  return (
    <section id="rating" className="scroll-mt-4 space-y-1">
      <SectionHeading level="eyebrow" as="h2">
        Rating
      </SectionHeading>
      <KeepPlaceForm anchor="rating" fields={{ intent: 'rate' }}>
        <div
          role="group"
          aria-label={rating > 0 ? `${rating} out of 5 stars` : 'No rating'}
          className="flex items-center"
        >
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
        </div>
      </KeepPlaceForm>
    </section>
  )
}
