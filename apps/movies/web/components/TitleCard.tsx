import { Artwork } from '@/components/ui/artwork'
import { Badge } from '@/components/ui/badge'
import { ItemCard } from '@/components/ui/item-card'
import { RatingStars } from '@/components/ui/rating-stars'
import { listHref } from '@/lib/listScope'
import type { Schemas } from '../lib/api.server'
import { mediaTypeLabel, posterUrl, releaseLabel, statusLabel } from '../lib/format'

type TitleCardProps = { title: Schemas['Title']; today: string; shared: boolean }

/** A title on the list. */
export function TitleCard({ title, today, shared }: TitleCardProps) {
  const release = releaseLabel(title.releaseDate ?? '', today)
  return (
    <ItemCard
      href={listHref(`/${title.id}`, shared)}
      title={title.title}
      artwork={<Artwork src={posterUrl(title.posterPath, 'w92')} title={title.title} size="md" />}
      meta={[mediaTypeLabel(title.type), release].filter(Boolean).join(' · ')}
      status={
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="secondary">{statusLabel(title.status)}</Badge>
          {title.newSeason && <Badge variant="warn">New season</Badge>}
          {title.onMyServices && <Badge variant="success">On my services</Badge>}
          {title.rating !== undefined && <RatingStars value={title.rating} />}
        </div>
      }
    />
  )
}
