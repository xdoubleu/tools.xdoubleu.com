import { accepted, type Visit } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { foodApi } from './api.server'

export type NamedKind = 'category' | 'store'

const ADDRESS = { category: '/food/categories', store: '/food/stores' } as const
const ONE = { category: '/food/categories/{id}', store: '/food/stores/{id}' } as const

const REFUSED: Partial<Record<number, string>> = {
  409: 'That name is already in use.',
  422: 'Give it a name.'
}

/** Adds, renames or deletes a category or a store. Returns why that was refused, if it was. */
export async function changeNamed(visit: Visit, kind: NamedKind, form: FormData) {
  const api = foodApi(visit)
  const params = { path: { id: text(form, 'id') } }
  const intent = text(form, 'intent')
  if (intent === 'delete') {
    accepted(visit, await api.DELETE(ONE[kind], { params }))
    return undefined
  }
  const body = { name: text(form, 'name') }
  const answer =
    intent === 'rename'
      ? await api.PUT(ONE[kind], { params, body })
      : await api.POST(ADDRESS[kind], { body })
  const refused = REFUSED[answer.response.status]
  if (!refused) accepted(visit, answer)
  return refused
}
