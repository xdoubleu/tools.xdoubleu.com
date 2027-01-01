import { type ReactNode } from 'react'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState, ErrorState } from '@/components/ui/states'
import type { Schemas } from '../lib/api.server'
import { named, viewHref, type ShelfId, type View } from '../lib/library'
import { GameList } from './GameList'
import { SeriesCards } from './SeriesCards'
import { WishlistCards } from './WishlistCards'

/** How many of each shelf the page with all of them shows. */
const GLIMPSE = 24

interface ShelvesProps {
  view: View
  library: Schemas['Library']
  /** Null when they could not be loaded. */
  wishlist: Schemas['WishlistGame'][] | null
  series: Schemas['Series'][] | null
  /** Already shown as playing now at the top of the page. */
  omitInProgress?: boolean
}

interface ShelfProps {
  title: string
  count: number
  /** The page with the whole shelf, if this isn't it. */
  href?: string
  children: ReactNode
}

function Shelf({ title, count, href, children }: ShelfProps) {
  return (
    <section className="mb-6 space-y-3">
      <SectionHeading>{`${title} (${count})`}</SectionHeading>
      {children}
      {href && (
        <a href={href} className="inline-flex min-h-11 items-center font-medium underline">
          {`Show all ${count}`}
        </a>
      )}
    </section>
  )
}

type OwnedShelf = { id: ShelfId; title: string; games: Schemas['Game'][] }

function ownedShelves({ notStarted, inProgress, completed }: Schemas['Library']): OwnedShelf[] {
  const owned = [...inProgress, ...notStarted, ...completed]
  return [
    { id: 'favourites', title: 'Favourites', games: owned.filter((game) => game.favourite) },
    { id: 'in-progress', title: 'In progress', games: inProgress },
    { id: 'not-started', title: 'Not started', games: notStarted },
    { id: 'done', title: 'Completed', games: completed }
  ]
}

/** The games on the chosen shelf, or a glimpse of every shelf. */
export function Shelves({ view, library, wishlist, series, omitInProgress = false }: ShelvesProps) {
  const { shelf, search } = view
  const all = shelf === 'all'
  const nothing = search ? 'No games match your search.' : 'No games on this shelf.'

  if (shelf === 'series') {
    if (!series) return <ErrorState what="game series" placement="page" />
    const found = named(series, search)
    if (found.length === 0) return <EmptyState>{search ? nothing : 'No series yet.'}</EmptyState>
    return <SeriesCards series={found} from={viewHref(view)} />
  }

  const owned = ownedShelves(library)
    .filter(({ id }) => (all || id === shelf) && !(omitInProgress && id === 'in-progress'))
    .map((one) => ({ ...one, games: named(one.games, search) }))
    .filter(({ games }) => games.length > 0)
  const wished = all || shelf === 'wishlist' ? named(wishlist ?? [], search) : []
  const failed = wishlist === null && (all || shelf === 'wishlist')

  return (
    <>
      {owned.map(({ id, title, games }) => {
        const part = all && games.length > GLIMPSE
        return (
          <Shelf
            key={id}
            title={title}
            count={games.length}
            href={part ? viewHref({ ...view, shelf: id }) : undefined}
          >
            <GameList
              id={id}
              games={part ? games.slice(0, GLIMPSE) : games}
              from={viewHref(view)}
            />
          </Shelf>
        )
      })}
      {wished.length > 0 && (
        <Shelf title="Wishlist" count={wished.length}>
          <WishlistCards games={wished} />
        </Shelf>
      )}
      {failed && <ErrorState what="Steam wishlist" placement="page" />}
      {!failed && owned.length + wished.length === 0 && <EmptyState>{nothing}</EmptyState>}
    </>
  )
}
