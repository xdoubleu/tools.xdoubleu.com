const MODES = ['all', 'solo', 'co-op'] as const
export type Mode = (typeof MODES)[number]

const MODE_NAMES: Record<Mode, string> = { all: 'All', solo: 'Solo', 'co-op': 'Co-op' }

export const SHELVES = [
  { id: 'all', name: 'All' },
  { id: 'wishlist', name: 'Wishlist' },
  { id: 'series', name: 'Series' },
  { id: 'not-started', name: 'Not started' },
  { id: 'in-progress', name: 'In progress' },
  { id: 'done', name: 'Done' },
  { id: 'favourites', name: 'Favourites' }
] as const
export type ShelfId = (typeof SHELVES)[number]['id']

/** What part of the library a page shows; its address says so. */
export interface View {
  shelf: ShelfId
  mode: Mode
  search: string
}

export const readMode = (params: URLSearchParams): Mode =>
  MODES.find((mode) => mode === params.get('mode')) ?? 'all'

export const readView = (params: URLSearchParams): View => ({
  shelf: SHELVES.find(({ id }) => id === params.get('shelf'))?.id ?? 'all',
  mode: readMode(params),
  search: params.get('q')?.trim() ?? ''
})

/** An address with what differs from the usual. */
export function address(path: string, query: Record<string, string>): string {
  const params = new URLSearchParams(
    Object.entries(query).filter(([, value]) => value !== '' && value !== 'all')
  )
  return params.size ? `${path}?${params}` : path
}

export const viewHref = ({ shelf, mode, search }: View) => address('/', { shelf, mode, q: search })

/** The play modes as tabs; `hrefOf` gives the same page in another mode. */
export const modeTabs = (hrefOf: (mode: Mode) => string) =>
  MODES.map((mode) => ({ href: hrefOf(mode), label: MODE_NAMES[mode] }))

type Named = { name: string }

/** The ones whose name has the search in it. */
export function named<T extends Named>(items: T[], search: string): T[] {
  const wanted = search.toLowerCase()
  return items.filter(({ name }) => name.toLowerCase().includes(wanted))
}

/** "10–19%", for the address of a range. */
const rangeName = (bucket: string) => {
  const from = Number(bucket) * 10
  return from >= 100 ? '100%' : `${from}–${from + 9}%`
}

/** A page of a game, which leads back to the page it was opened from. */
export const gameHref = (id: number, from: string) => address(`/${id}`, { from })

/** Where a game's page leads back to, from what its address says. */
export function originOf(from: string | null) {
  const range = /^\/distribution\/(\d+)(\?|$)/.exec(from ?? '')
  if (from && range) return { href: from, label: rangeName(range[1]) }
  if (from && /^\/stats(\?|$)/.test(from)) return { href: from, label: 'Stats' }
  return { href: from && /^\/(\?|$)/.test(from) ? from : '/', label: 'Library' }
}
