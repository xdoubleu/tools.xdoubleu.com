import type { Visit } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { booksApi, problemWith, refuse } from './api.server'

const number = (form: FormData, key: string) => Number(text(form, key)) || 0

/** How a book stands, as every form that changes one part of it sends along. */
const standing = (form: FormData) => ({
  status: text(form, 'status'),
  favourite: text(form, 'favourite') !== '',
  rating: number(form, 'rating')
})

const DAY = /^\d{4}-\d{2}-\d{2}$/

function daysIn(form: FormData): string[] {
  const days = form.getAll('day').filter((day) => typeof day === 'string' && DAY.test(day))
  return [...new Set(days.map(String))].sort()
}

function progressIn(form: FormData) {
  const amount = Math.max(0, Math.round(number(form, 'amount')))
  return text(form, 'mode') === 'percent'
    ? { mode: 'percent' as const, percent: Math.min(100, amount) }
    : { mode: 'pages' as const, page: amount }
}

/** The chapter is sent as "part.xhtml#120": the part, and how far into it. */
function anchorsIn(form: FormData) {
  const pages = form.getAll('anchor-page').map(Number)
  return form.getAll('anchor-chapter').flatMap((chapter, i) => {
    const at = String(chapter)
    const split = at.lastIndexOf('#')
    if (split < 1 || !(pages[i] > 0)) return []
    return [{ page: pages[i], href: at.slice(0, split), offset: Number(at.slice(split + 1)) }]
  })
}

/** Does what a form about a book in the library asks. Returns what went wrong, if it was refused. */
export async function changeBook(visit: Visit, form: FormData): Promise<string | undefined> {
  const api = booksApi(visit)
  const params = { path: { id: text(form, 'book') } }
  const tagged = { path: { id: params.path.id, name: text(form, 'tag') } }
  const tell = (change: Parameters<typeof problemWith>[1]) => problemWith(visit, change)
  switch (text(form, 'intent')) {
    case 'status': {
      const own = text(form, 'new-shelf')
      const body = { ...standing(form), ...(own && { status: own }) }
      return tell(await api.PUT('/books/library/{id}/status', { params, body }))
    }
    case 'progress':
      return tell(await api.PUT('/books/library/{id}/progress', { params, body: progressIn(form) }))
    case 'finished':
      return tell(
        await api.PUT('/books/library/{id}/finished', { params, body: { days: daysIn(form) } })
      )
    case 'tag':
      if (!tagged.path.name) return 'Type a tag first.'
      return tell(await api.PUT('/books/library/{id}/tags/{name}', { params: tagged }))
    case 'untag':
      return tell(await api.DELETE('/books/library/{id}/tags/{name}', { params: tagged }))
    case 'kobo-on':
      return tell(await api.PUT('/books/library/{id}/kobo-sync', { params }))
    case 'kobo-off':
      return tell(await api.DELETE('/books/library/{id}/kobo-sync', { params }))
    case 'convert':
      return tell(await api.POST('/books/library/{id}/kepub', { params }))
    case 'copy': {
      const body = {
        pageCount: number(form, 'pages'),
        textStartPage: number(form, 'text-start'),
        anchors: anchorsIn(form)
      }
      return tell(await api.PUT('/books/library/{id}/copy', { params, body }))
    }
    default:
      return refuse()
  }
}

/** Follows, drops or takes back a series, as the form asks. */
export async function changeSeries(visit: Visit, name: string, intent: string) {
  const api = booksApi(visit)
  const params = { path: { name } }
  switch (intent) {
    case 'follow':
      return problemWith(visit, await api.PUT('/books/series/{name}', { params }))
    case 'drop':
      return problemWith(visit, await api.PUT('/books/series/{name}/drop', { params }))
    case 'undrop':
      return problemWith(visit, await api.DELETE('/books/series/{name}/drop', { params }))
    case 'not-a-series':
      return problemWith(visit, await api.PUT('/books/series/{name}/not-a-series', { params }))
    case 'a-series':
      return problemWith(visit, await api.DELETE('/books/series/{name}/not-a-series', { params }))
    default:
      return refuse()
  }
}

const optional = (form: FormData, key: string) => {
  const value = text(form, key)
  return value === '' || Number.isNaN(Number(value)) ? undefined : Number(value)
}

/** The series fields of a form, or nothing without a name. */
export function seriesIn(form: FormData) {
  const name = text(form, 'series')
  if (!name) return undefined
  return {
    name,
    position: optional(form, 'position'),
    positionEnd: optional(form, 'position-end'),
    total: optional(form, 'total')
  }
}

/** Puts the book of a form in the library. */
export async function addBook(visit: Visit, form: FormData): Promise<string | undefined> {
  const title = text(form, 'title')
  if (!title) return 'Type a title first.'
  const body = {
    provider: text(form, 'provider') || 'manual',
    title,
    author: text(form, 'author'),
    isbn13: text(form, 'isbn13'),
    coverUrl: text(form, 'cover-url'),
    description: text(form, 'description'),
    status: text(form, 'status'),
    series: seriesIn(form)
  }
  return problemWith(visit, await booksApi(visit).POST('/books/library', { body }))
}
