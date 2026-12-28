import { type Visit } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { isShared, listQuery, saveProblem, tasteApi } from './api.server'
import { FEEDBACK } from './format'

const MOST_STARS = 5

const refuse = (): never => {
  throw new Response(null, { status: 400 })
}

/** Says how a pick landed, or takes that back. */
function judge(visit: Visit, params: PickParams, value: string) {
  const at = '/taste/picks/{id}/feedback'
  if (value === 'none') return tasteApi(visit).DELETE(at, { params })
  const feedback = FEEDBACK.find((one) => one.value === value)?.value ?? refuse()
  return tasteApi(visit).PUT(at, { params, body: { feedback } })
}

function markSeen(visit: Visit, params: PickParams, form: FormData) {
  const rating = Number(text(form, 'rating'))
  if (!Number.isInteger(rating) || rating < 0 || rating > MOST_STARS) refuse()
  const body = { rating, unknownDate: form.has('longAgo') }
  return tasteApi(visit).POST('/taste/picks/{id}/seen', { params, body })
}

const paramsOf = (visit: Visit, form: FormData) => ({
  path: { id: text(form, 'id') },
  query: listQuery(isShared(visit))
})

type PickParams = ReturnType<typeof paramsOf>

function send(visit: Visit, form: FormData) {
  const params = paramsOf(visit, form)
  const feedback = text(form, 'feedback')
  if (feedback) return judge(visit, params, feedback)
  const api = tasteApi(visit)
  switch (text(form, 'intent')) {
    case 'save':
      return api.PUT('/taste/picks/{id}/saved', { params })
    case 'unsave':
      return api.DELETE('/taste/picks/{id}/saved', { params })
    case 'accept':
      return api.POST('/taste/picks/{id}/accept', { params })
    case 'seen':
      return markSeen(visit, params, form)
    default:
      return refuse()
  }
}

/** Does to a pick what a form asks, and returns what went wrong, if anything did. */
export async function changePick(visit: Visit, form: FormData): Promise<string | undefined> {
  return saveProblem(visit, await send(visit, form))
}
