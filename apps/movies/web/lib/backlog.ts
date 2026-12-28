import { LIST_PARAM } from '@/lib/listScope'
import { NEW_SEASONS, STATUSES, STATUS_LABELS } from './format'

const PAGE_SIZE = 48

export const TYPES = [
  { value: '', label: 'All types' },
  { value: 'movie', label: 'Movies' },
  { value: 'series', label: 'Series' }
] as const

export const STATUS_CHOICES = [
  { value: '', label: 'All statuses' },
  // It narrows Watched, so it sits right after it.
  ...STATUSES.flatMap((value) => [
    { value, label: STATUS_LABELS[value] },
    ...(value === 'watched' ? [{ value: NEW_SEASONS, label: 'New seasons' } as const] : [])
  ])
] as const

export const SORTS = [
  { value: 'added', label: 'Recently added' },
  { value: 'title', label: 'Title' },
  { value: 'release', label: 'Release date' },
  { value: 'rating', label: 'Rating' }
] as const

type Choice<T> = { value: T }

const chosen = <T extends string>(choices: readonly Choice<T>[], value: string | null): T =>
  (choices.find((choice) => choice.value === value) ?? choices[0]).value

/** Which part of the list a page shows; its address says so. */
export const readFilter = (params: URLSearchParams) => ({
  search: params.get('q')?.trim() ?? '',
  type: chosen(TYPES, params.get('type')),
  status: chosen(STATUS_CHOICES, params.get('status')),
  sort: chosen(SORTS, params.get('sort')),
  onMyServices: params.has('services'),
  page: Math.max(1, Math.trunc(Number(params.get('page'))) || 1)
})

export type Filter = ReturnType<typeof readFilter>

/** Whether the filter leaves something out; the sort alone doesn't. */
export const narrows = ({ search, type, status, onMyServices }: Filter) =>
  Boolean(search || type || status || onMyServices)

/** What the API needs to know for a filter. */
export function filterQuery({ search, type, status, sort, onMyServices, page }: Filter) {
  return {
    search: search.slice(0, 200) || undefined,
    type: type || undefined,
    status: status === NEW_SEASONS ? undefined : status || undefined,
    newSeason: status === NEW_SEASONS || undefined,
    onMyServices: onMyServices || undefined,
    sort,
    limit: PAGE_SIZE,
    offset: (page - 1) * PAGE_SIZE
  }
}

/** The address of another page of the same list. */
export function pageHref(params: string, page: number): string {
  const next = new URLSearchParams(params)
  if (page > 1) next.set('page', String(page))
  else next.delete('page')
  return next.size ? `/?${next}` : '/'
}

/** The hidden field that keeps a form on the family's list. */
export const LIST_FIELD = { name: LIST_PARAM, value: 'shared' }
