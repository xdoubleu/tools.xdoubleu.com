import { fromInput, toInput } from '@platform/lib/times'
import type { Schemas } from './api.server'
import { STATION_CLOCK } from './journeys'

type Station = Schemas['Station']

export const MAX_LABEL = 100

/** The search in the page's address. A station is an id or what someone typed. */
export interface Search {
  from: string
  to: string
  /** As the input sends it, on the station's clock; empty is now. */
  when: string
  arrive: boolean
}

export function readSearch(params: URLSearchParams): Search {
  const text = (key: string) => (params.get(key) ?? '').trim()
  return {
    from: text('from'),
    to: text('to'),
    when: text('when'),
    arrive: params.get('by') === 'arrive'
  }
}

export function planHref({ from, to, when = '', arrive = false }: Partial<Search>): string {
  const params = new URLSearchParams()
  if (from) params.set('from', from)
  if (to) params.set('to', to)
  if (when) params.set('when', when)
  if (arrive) params.set('by', 'arrive')
  return `/trains?${params}`
}

/** The time to search for, or null when it is none. */
export function searchTime(when: string): string | null {
  try {
    return fromInput(when, STATION_CLOCK) || new Date().toISOString()
  } catch {
    return null
  }
}

export const nowInput = () => toInput(new Date().toISOString(), STATION_CLOCK)

/** One end of the journey: what was typed, and the stations that can be meant. */
export interface End {
  text: string
  /** Null when iRail could not tell. */
  choices: Station[] | null
}

/** The station, once it is clear which one is meant. */
export function chosen({ choices }: End): Station | null {
  return choices?.length === 1 ? choices[0] : null
}

export const pairLabel = (from: Pick<Station, 'name'>, to: Pick<Station, 'name'>) =>
  `${from.name} → ${to.name}`.slice(0, MAX_LABEL)
