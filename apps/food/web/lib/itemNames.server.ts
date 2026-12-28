import { accepted, type Visit } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { foodApi, refuse } from './api.server'

/** Changes how items are bought. Returns why that was refused, if it was. */
export async function changeItemNames(visit: Visit): Promise<string | undefined> {
  const form = await visit.request.formData()
  const api = foodApi(visit)
  const name = text(form, 'name')
  const into = text(form, 'into')
  switch (text(form, 'intent')) {
    case 'leave-out':
    case 'put-back': {
      const body = { name, excluded: text(form, 'intent') === 'leave-out' }
      accepted(visit, await api.PUT('/food/item-names/excluded', { body }))
      return undefined
    }
    case 'split':
      accepted(visit, await api.PUT('/food/item-names/merged', { body: { name, into: '' } }))
      return undefined
    case 'merge': {
      if (!into) return `Say as what to buy ${name}.`
      const answer = await api.PUT('/food/item-names/merged', { body: { name, into } })
      if (answer.response.status === 422) return `${name} can’t be bought as itself.`
      accepted(visit, answer)
      return undefined
    }
    default:
      return refuse()
  }
}
