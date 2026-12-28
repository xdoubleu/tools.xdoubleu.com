import { data, redirect } from 'react-router'
import { accepted, answered, apiClient, type Visit } from '@platform/lib/api.server'
import { anchor } from '@platform/lib/forms'
import type { components, paths } from './api'
import { allBooks } from './library'

export type Schemas = components['schemas']

/** Calls the API of Books for the visitor. */
export const booksApi = (visit: Visit) => apiClient<paths>(visit)

export const loadLibrary = async (visit: Visit) =>
  answered(visit, await booksApi(visit).GET('/books/library'))

/** Refuses a form or address that no page of ours makes. */
export function refuse(status = 400): never {
  throw new Response(null, { status })
}

/** The library, and the book in it with the ID of a page's address. */
export async function loadBook(visit: Visit, id = '') {
  const library = await loadLibrary(visit)
  const entry = allBooks(library).find((one) => one.id === id)
  return entry ? { library, entry } : refuse(404)
}

/** Whether the visitor may change the catalogue that everyone shares. */
export async function isAdmin(visit: Visit): Promise<boolean> {
  const { data } = await booksApi(visit).GET('/books/catalog/scan')
  return data !== undefined
}

/** The series someone follows or started; none when that can't be told now. */
export async function loadSeriesList(visit: Visit): Promise<Schemas['SeriesSummary'][]> {
  const { data } = await booksApi(visit).GET('/books/series')
  return data ?? []
}

type Refusal = { detail?: string }
type Change = { response: Response; error?: Refusal }

/** What to tell someone whose change was refused; anything but a refusal is an error page. */
export function problemWith(visit: Visit, change: Change): string | undefined {
  if (![409, 413, 422].includes(change.response.status)) {
    accepted(visit, change)
    return undefined
  }
  const detail = change.error?.detail ?? 'that could not be saved'
  return `${detail.charAt(0).toUpperCase()}${detail.slice(1)}.`
}

/** Back to the page a form is on, or the page again with what went wrong. */
export function afterForm(visit: Visit, form: FormData, problem?: string) {
  if (problem) return data({ error: problem }, 422)
  const { pathname, search } = new URL(visit.request.url)
  return redirect(pathname + search + anchor(form))
}
