const STEP = 20
// The most the API gives at once.
const CHUNK = 100
const MOST = 1000

/** How many items a page shows, which "Load more" makes more. */
export function shownOn(url: URL): number {
  const asked = Math.trunc(Number(url.searchParams.get('show')))
  return Math.min(Math.max(asked || STEP, STEP), MOST)
}

export type Page<Item> = { items: Item[]; more: boolean }
type Range = { limit: number; offset: number }

/** The first items of a list, in as many calls as that takes. */
export async function firstOf<Item>(
  count: number,
  load: (range: Range) => Promise<Page<Item>>
): Promise<Page<Item>> {
  const items: Item[] = []
  let more = true
  while (more && items.length < count) {
    const limit = Math.min(CHUNK, count - items.length)
    const page = await load({ limit, offset: items.length })
    items.push(...page.items)
    more = page.more && page.items.length > 0
  }
  return { items, more }
}

/** The page without what it says about the last change. */
export function pageAt(url: URL): string {
  const kept = new URLSearchParams()
  for (const name of ['show', 'feed']) {
    const value = url.searchParams.get(name)
    if (value) kept.set(name, value)
  }
  return kept.size > 0 ? `${url.pathname}?${kept}` : url.pathname
}

/** The page with something added to its address. */
export const pageWith = (page: string, more: Record<string, string>) =>
  `${page}${page.includes('?') ? '&' : '?'}${new URLSearchParams(more)}`

/** The page with more items; none when that is all it can show. */
export function moreAt(url: URL, more: boolean): string | undefined {
  const shown = shownOn(url)
  if (!more || shown >= MOST) return undefined
  const next = new URL(url)
  next.searchParams.set('show', String(shown + STEP))
  return pageAt(next)
}

/** The stream page an article came from; the stream when it is missing or unsafe. */
export function streamPage(raw: string | null | undefined): string {
  if (!raw || !raw.startsWith('/') || raw.startsWith('//') || raw.startsWith('/\\')) return '/'
  try {
    const url = new URL(raw, 'http://page.invalid')
    if (url.origin !== 'http://page.invalid') return '/'
    return pageAt(url)
  } catch {
    return '/'
  }
}
