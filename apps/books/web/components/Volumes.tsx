import { Badge } from '@/components/ui/badge'
import { ItemCard } from '@/components/ui/item-card'
import type { Schemas } from '../lib/api.server'
import { statusLabel } from '../lib/bookShelves'
import { placeLabel } from '../lib/volumes'
import { Cover } from './Cover'
import { AddForm } from './ExternalList'

type VolumeProps = { volume: Schemas['Volume']; shelves: string[] }

/** A volume of a series: one someone has, one an omnibus holds, or one to add. */
function Volume({ volume, shelves }: VolumeProps) {
  const { book: own, external, coveredBy } = volume
  const place = placeLabel(volume.position)
  if (own) {
    const { title, cover } = own.book
    return (
      <ItemCard
        href={`/${own.id}`}
        title={title}
        artwork={<Cover title={title} src={cover} />}
        meta={place || undefined}
        status={
          <Badge variant={own.status === 'read' ? 'success' : 'secondary'}>
            {statusLabel(own.status)}
          </Badge>
        }
      />
    )
  }
  if (!external) return null
  const { title, coverUrl, authors, isbn13, provider } = external
  const artwork = <Cover title={title} src={coverUrl} />
  if (coveredBy) {
    const read = coveredBy.status === 'read'
    return (
      <ItemCard
        href={`/${coveredBy.id}`}
        title={title}
        artwork={artwork}
        meta={[place, `In ${coveredBy.book.title}`].filter(Boolean).join(' · ')}
        status={
          <Badge variant={read ? 'success' : 'secondary'}>
            {read ? 'Read in omnibus' : 'In omnibus'}
          </Badge>
        }
      />
    )
  }
  return (
    <ItemCard
      href={isbn13 && `/external/${provider}/${isbn13}`}
      title={title}
      artwork={artwork}
      meta={[place, authors.join(', ')].filter(Boolean).join(' · ') || undefined}
      status={<Badge variant="warn">Not in library</Badge>}
      actions={<AddForm book={external} shelves={shelves} />}
    />
  )
}

type VolumesProps = { volumes: Schemas['Volume'][]; shelves: string[] }

export const Volumes = ({ volumes, shelves }: VolumesProps) => (
  <ol className="grid grid-cols-1 gap-3 sm:grid-cols-2">
    {volumes.map((volume, i) => (
      <li key={i}>
        <Volume volume={volume} shelves={shelves} />
      </li>
    ))}
  </ol>
)
