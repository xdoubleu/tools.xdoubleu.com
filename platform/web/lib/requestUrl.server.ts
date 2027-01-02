/** The page URL behind a React Router data request, without its `.data` suffix. */
export function normalizedPageUrl(raw: string): string {
  const url = new URL(raw)
  const path = url.pathname
  if (path.endsWith('/_.data')) url.pathname = path.slice(0, -'_.data'.length) || '/'
  else if (path.endsWith('.data')) url.pathname = path.slice(0, -'.data'.length) || '/'
  else return raw
  url.searchParams.delete('_routes')
  return url.href
}

interface RequestCarrier {
  request: Request
}

/** Lets loaders and actions see the page's URL, also on client-side data requests. */
export function normalizeDataRequest({ request }: RequestCarrier) {
  const normalized = normalizedPageUrl(request.url)
  if (normalized === request.url) return
  Object.defineProperty(request, 'url', { value: normalized, configurable: true })
}
