import type { Schemas } from './api.server'

/**
 * Trains run on the clock of the station, whatever the visitor's own: the boards, the
 * tickets and the reasons the API gives all use this one.
 */
export const STATION_CLOCK = 'Europe/Brussels'

export const journeyHref = (id: string) => `/trains/${encodeURIComponent(id)}`

/** "1h 5m" between two instants. */
export function duration(from: string, to: string): string {
  const minutes = Math.round((Date.parse(to) - Date.parse(from)) / 60_000)
  const hours = Math.floor(minutes / 60)
  return hours > 0 ? `${hours}h ${minutes % 60}m` : `${minutes}m`
}

export function changes(transfers: number): string {
  if (transfers === 0) return 'Direct'
  return transfers === 1 ? '1 change' : `${transfers} changes`
}

const HOUR = 3_600_000

/** Whether the journey can still change: until an hour after it should have ended. */
export function isLive({ arrivalAt }: Pick<Schemas['JourneyDetail'], 'arrivalAt'>): boolean {
  return Date.now() < Date.parse(arrivalAt) + HOUR
}
