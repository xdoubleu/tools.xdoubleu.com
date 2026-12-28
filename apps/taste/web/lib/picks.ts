import { DOMAINS, SAVED_VIEW, TRACKS } from './format'

export const VIEWS = [...TRACKS, { value: SAVED_VIEW, label: 'Saved' }] as const

/** The domain an address asks for; every domain when it names none that exists. */
export const readDomain = (params: URLSearchParams) =>
  DOMAINS.find(({ id }) => id === params.get('domain'))?.id

/** The picks an address asks for. */
export const readView = (params: URLSearchParams) =>
  (VIEWS.find(({ value }) => value === params.get('view')) ?? VIEWS[0]).value

/** The address of a page with this chosen; an empty value leaves its name out. */
export function hrefWith(path: string, params: string, chosen: Record<string, string>): string {
  const next = new URLSearchParams(params)
  // What was chosen before may have fewer pages.
  next.delete('page')
  for (const [name, value] of Object.entries(chosen)) {
    if (value) next.set(name, value)
    else next.delete(name)
  }
  return next.size ? `${path}?${next}` : path
}
