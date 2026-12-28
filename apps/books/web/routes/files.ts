import type { LoaderFunctionArgs } from 'react-router'
import { passFile } from '../lib/files.server'

export function loader(visit: LoaderFunctionArgs) {
  const { pathname, search } = new URL(visit.request.url)
  return passFile(visit, `/${pathname.slice(1)}${search}`)
}
