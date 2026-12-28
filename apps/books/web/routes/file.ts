import { redirect, type LoaderFunctionArgs } from 'react-router'
import { answered } from '@platform/lib/api.server'
import { booksApi, loadBook, refuse } from '../lib/api.server'

const FORMATS = ['epub', 'pdf', 'kepub'] as const

/** Leads to the file of a book, at an address that works for a short time. */
export async function loader(visit: LoaderFunctionArgs) {
  const asked = new URL(visit.request.url).searchParams.get('format')
  const format = FORMATS.find((one) => one === asked) ?? refuse(404)
  const { entry } = await loadBook(visit, visit.params.id)
  const params = { path: { id: entry.book.id }, query: { format } }
  const file = answered(visit, await booksApi(visit).GET('/books/library/{id}/file', { params }))
  return redirect(file.url)
}
