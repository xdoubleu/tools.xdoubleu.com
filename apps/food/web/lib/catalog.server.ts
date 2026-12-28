import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { foodApi } from './api.server'
import { nameKey, type Line } from './lines'
import { hasName } from './shoppinglist/names'

/** The categories, and the names of items with the category each has. */
export async function getCatalog(visit: Visit) {
  const api = foodApi(visit)
  const [categories, names] = await Promise.all([
    api.GET('/food/categories'),
    api.GET('/food/item-names')
  ])
  return { categories: answered(visit, categories), names: answered(visit, names) }
}

export type Catalog = Awaited<ReturnType<typeof getCatalog>>

/** The category called name, which is made if there is none. */
async function categoryNamed(visit: Visit, name: string, { categories }: Catalog) {
  const known = categories.find((one) => hasName([one], name))
  if (known) return known.id
  const made = answered(visit, await foodApi(visit).POST('/food/categories', { body: { name } }))
  categories.push(made)
  return made.id
}

type Choice = Pick<Line, 'name' | 'category' | 'newCategory'>

/** Remembers the categories chosen in a form. A name keeps its own when none is chosen. */
export async function saveCategories(visit: Visit, lines: Choice[], catalog: Catalog) {
  const known = new Map(catalog.names.map((one) => [one.name, one.categoryId]))
  for (const { name, category, newCategory } of lines) {
    const categoryId = newCategory ? await categoryNamed(visit, newCategory, catalog) : category
    if (!categoryId || known.get(nameKey(name)) === categoryId) continue
    const body = { name, categoryId }
    accepted(visit, await foodApi(visit).PUT('/food/item-names/category', { body }))
  }
}
