import type { Schemas } from './api.server'

/** The day of a watch on the visitor's calendar, for a date field; '' when unknown. */
export const watchDay = ({ at }: Schemas['Watch'], timeZone: string) =>
  at ? Temporal.Instant.from(at).toZonedDateTimeISO(timeZone).toPlainDate().toString() : ''

export type OfferGroup = { type: string; offers: Schemas['Offer'][] }

/** Offers of the same kind together, in the order they came. */
export function groupOffers(offers: Schemas['Offer'][]): OfferGroup[] {
  const groups: OfferGroup[] = []
  for (const offer of offers) {
    const last = groups.at(-1)
    if (last?.type === offer.type) last.offers.push(offer)
    else groups.push({ type: offer.type, offers: [offer] })
  }
  return groups
}
