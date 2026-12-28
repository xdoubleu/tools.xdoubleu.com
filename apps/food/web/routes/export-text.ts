import type { LoaderFunctionArgs } from 'react-router'
import { loadExport } from '../lib/shopping.server'

/** The shopping list as a file. */
export async function loader(visit: LoaderFunctionArgs) {
  const { text } = await loadExport(visit)
  return new Response(text, {
    headers: {
      'Content-Type': 'text/plain; charset=utf-8',
      'Content-Disposition': 'attachment; filename="shopping-list.txt"',
      'Cache-Control': 'private, no-store'
    }
  })
}
