import { accepted, type Visit } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { foodApi, refuse } from './api.server'
import { getCatalog, saveCategories } from './catalog.server'
import { itemOf, readLines, type Line } from './lines'
import { readTicks, ticksCookie } from './ticks'

interface Done {
  to: string
  headers?: Record<string, string>
}

interface Refused {
  error: string
  /** What to correct in the form that adds. */
  line?: Line
}

/** The page someone was on, with what it left out. */
function pageOf({ request }: Visit, id: string) {
  const { pathname, searchParams } = new URL(request.url)
  searchParams.delete('add')
  return `${pathname}${searchParams.size ? `?${searchParams}` : ''}${id}`
}

function tick(visit: Visit, form: FormData): Done {
  const key = text(form, 'key')
  // The cookie holds these with dots between them.
  if (!/^[\w-]{1,8}$/.test(key)) refuse()
  const ticks = readTicks(visit.request)
  const now = ticks.includes(key) ? ticks.filter((one) => one !== key) : [...ticks, key]
  return { to: pageOf(visit, `#item-${key}`), headers: { 'Set-Cookie': ticksCookie(now) } }
}

const REFUSED = 'An item needs a name, and its amount can’t be below zero.'

/** Adds, changes, removes or ticks off an item. */
export async function changeShopping(visit: Visit): Promise<Done | Refused> {
  const form = await visit.request.formData()
  const intent = text(form, 'intent')
  if (intent === 'tick') return tick(visit, form)

  const api = foodApi(visit)
  const params = { path: { id: text(form, 'id') } }
  if (intent === 'remove') {
    accepted(visit, await api.DELETE('/food/shopping/{id}', { params }))
    return { to: pageOf(visit, '') }
  }
  const adds = intent === 'add'
  const [line] = readLines(form)
  if (!line) return { error: REFUSED }
  const body = itemOf(line)
  const answer = adds
    ? await api.POST('/food/shopping', { body })
    : await api.PUT('/food/shopping/{id}', { params, body })
  if (answer.response.status === 422) return { error: REFUSED, ...(adds && { line }) }
  accepted(visit, answer)
  await saveCategories(visit, [line], await getCatalog(visit))
  // Whoever adds one item often adds another.
  return { to: adds ? '/shoppinglist?add' : pageOf(visit, anchor(form)) }
}
