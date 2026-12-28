import { accepted, type Visit } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { foodApi, refuse } from './api.server'
import { getCatalog } from './catalog.server'
import { readLines } from './lines'

/** Saves the categories that differ from what is known; '' takes one away. */
async function saveAll(visit: Visit, form: FormData) {
  const { names } = await getCatalog(visit)
  const known = new Map(names.map((one) => [one.name, one.categoryId]))
  for (const { name, category } of readLines(form)) {
    if ((known.get(name) ?? '') === category) continue
    const body = { name, categoryId: category }
    accepted(visit, await foodApi(visit).PUT('/food/item-names/category', { body }))
  }
}

/** Changes how items are bought. Returns why that was refused, if it was. */
export async function changeItemNames(visit: Visit): Promise<string | undefined> {
  const form = await visit.request.formData()
  const api = foodApi(visit)
  const name = text(form, 'name')
  const into = text(form, 'into')
  switch (text(form, 'intent')) {
    case 'categories':
      await saveAll(visit, form)
      return undefined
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
