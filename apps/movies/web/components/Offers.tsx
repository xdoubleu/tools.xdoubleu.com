import { Badge } from '@/components/ui/badge'
import { SectionHeading } from '@/components/ui/section-heading'
import type { Schemas } from '../lib/api.server'
import { logoUrl } from '../lib/format'
import { groupOffers } from '../lib/watches'

const TYPE_NAMES: Record<string, string> = {
  flatrate: 'Stream',
  free: 'Free',
  ads: 'With ads',
  rent: 'Rent',
  buy: 'Buy'
}

type OfferItemProps = { offer: Schemas['Offer'] }

function OfferItem({ offer: { name, logoPath, mine } }: OfferItemProps) {
  return (
    <li className="flex items-center gap-2 text-sm">
      {logoPath && (
        <img
          src={logoUrl(logoPath)}
          alt=""
          width={32}
          height={32}
          loading="lazy"
          className="rounded-lg"
        />
      )}
      {name}
      {mine && <Badge variant="success">Yours</Badge>}
    </li>
  )
}

type OffersProps = { offers: Schemas['Offer'][]; watchLink: string }

/** Where a title can be watched in Belgium. */
export function Offers({ offers, watchLink }: OffersProps) {
  return (
    <section className="space-y-2">
      <SectionHeading level="eyebrow" as="h2">
        Where to watch (BE)
      </SectionHeading>
      {offers.length === 0 && (
        <p className="text-sm text-muted">Not available to stream in Belgium</p>
      )}
      {groupOffers(offers).map((group) => (
        <div key={group.type}>
          <SectionHeading level="eyebrow" as="h3" className="mb-1">
            {TYPE_NAMES[group.type] ?? group.type}
          </SectionHeading>
          <ul className="flex flex-wrap gap-x-4 gap-y-2">
            {group.offers.map((offer) => (
              <OfferItem key={offer.id} offer={offer} />
            ))}
          </ul>
        </div>
      ))}
      <p className="text-xs text-muted">
        Streaming availability data by JustWatch.
        {watchLink && (
          <a
            href={watchLink}
            target="_blank"
            rel="noopener noreferrer"
            className="ml-1 inline-flex min-h-11 items-center underline"
          >
            See all on TMDB
          </a>
        )}
      </p>
    </section>
  )
}
