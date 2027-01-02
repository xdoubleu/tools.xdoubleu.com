import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/cn'
import { keepPlaceSubmit } from '@platform/lib/keepPlace'

interface FavouriteFormProps {
  id: number
  name: string
  favourite: boolean
  /** Where on the page to come back to. */
  anchor?: string
  className?: string
}

/** The heart of a game: one tap turns it on or off. */
export function FavouriteForm({ id, name, favourite, anchor = '', className }: FavouriteFormProps) {
  return (
    <form method="post" data-keep-place onSubmit={keepPlaceSubmit}>
      <Input type="hidden" name="id" value={id} readOnly />
      <Input type="hidden" name="anchor" value={anchor} readOnly />
      <Button
        type="submit"
        name="intent"
        value={favourite ? 'unfavourite' : 'favourite'}
        variant="ghost"
        size="icon"
        aria-label={favourite ? `Remove ${name} from favourites` : `Add ${name} to favourites`}
        className={cn('text-lg leading-none', favourite ? 'text-star' : 'text-muted', className)}
      >
        {favourite ? '♥' : '♡'}
      </Button>
    </form>
  )
}
