import type { LoaderFunctionArgs } from 'react-router'
import { passFile } from '../lib/files.server'

const DMG = '/downloads/kobo-gateway.dmg'
const FEED = '/downloads/kobo-gateway/'

/** Streams the Kobo Gateway's GitHub release assets behind Books' auth. */
export function loader(visit: LoaderFunctionArgs) {
  const { pathname } = new URL(visit.request.url)
  const name =
    pathname === DMG
      ? 'kobo-gateway.dmg'
      : pathname.startsWith(FEED)
        ? pathname.slice(FEED.length)
        : ''
  if (!name || name.includes('/') || name.includes('..')) {
    return new Response(null, { status: 404 })
  }
  return passFile(visit, `/books/kobo-gateway/downloads/${encodeURIComponent(name)}`)
}
