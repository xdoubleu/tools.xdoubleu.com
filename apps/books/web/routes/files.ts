import type { LoaderFunctionArgs } from 'react-router'
import { passFile } from '../lib/files.server'

/** A cover, or a page of a book; read from the address, as names in a book can hold a "%". */
export function loader(visit: LoaderFunctionArgs) {
  const { pathname, search } = new URL(visit.request.url)
  const [, kind, id, ...rest] = pathname.split('/')
  const file = kind === 'cover' ? `cover/${id}` : `book/${id}/webpub/${rest.join('/')}`
  return passFile(visit, `/books/api/${file}${search}`)
}
