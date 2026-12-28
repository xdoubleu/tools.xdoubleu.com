import { answered, type Visit } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { allPlans, foodApi, type Schemas } from './api.server'
import { getCatalog, type Catalog } from './catalog.server'
import { nameKey } from './lines'
import {
  formatAsTxt,
  formatForAppleNotes,
  formatGroupedAsTxt,
  formatGroupedForAppleNotes,
  groupByStore,
  prepareForExport,
  toExportGroups,
  type ShoppingItem
} from './shoppinglist/shoppingExport'

/** The groups of ingredients that the address leaves out. */
export const leftOut = ({ request }: Visit) => new URL(request.url).searchParams.getAll('without')

/** What the meals of every plan need, as the export adds it up. */
export async function plannedItems(visit: Visit): Promise<ShoppingItem[]> {
  const query = { without: leftOut(visit) }
  const plans = await allPlans(visit)
  const lists = await Promise.all(
    plans.map(({ id }) =>
      foodApi(visit).GET('/food/plans/{id}/ingredients', { params: { path: { id }, query } })
    )
  )
  return lists
    .flatMap((list) => answered(visit, list))
    .map(({ name, amount, unit, recipeName, group }) => ({
      name,
      amount: String(amount),
      unit,
      recipeName,
      groupName: group || undefined
    }))
}

/** The parts of the planned recipes that can be left out. */
export async function plannedGroups(visit: Visit) {
  const plans = await allPlans(visit)
  const lists = await Promise.all(
    plans.map(({ id }) =>
      foodApi(visit).GET('/food/plans/{id}/ingredient-groups', { params: { path: { id } } })
    )
  )
  return lists.flatMap((list) => answered(visit, list))
}

/** The items people added, under the name they are bought as. */
function ownItems(items: Schemas['ShoppingItem'][], { names }: Catalog): ShoppingItem[] {
  const merged = new Map(names.map((one) => [one.name, one.mergedInto]))
  return items.map(({ name, amount, unit }) => ({
    name: merged.get(nameKey(name)) || name,
    amount: String(amount),
    unit
  }))
}

/** The whole list to shop with, in the order of the store that the address names. */
export async function loadExport(visit: Visit) {
  const api = foodApi(visit)
  const store = new URL(visit.request.url).searchParams.get('store') ?? ''
  const [shopping, catalog, meals, stores] = await Promise.all([
    api.GET('/food/shopping'),
    getCatalog(visit),
    plannedItems(visit),
    api.GET('/food/stores')
  ])
  const own = ownItems(answered(visit, shopping), catalog)
  const shown = {
    store,
    stores: answered(visit, stores),
    items: prepareForExport(own, meals),
    uncategorized: 0,
    unordered: 0
  }
  const today = new Date(`${todayIn(visitorTimeZone(visit.request))}T12:00`)
  const flat = {
    ...shown,
    groups: null,
    text: formatAsTxt(own, meals),
    note: formatForAppleNotes(own, meals, today)
  }
  if (!store) return flat

  const params = { path: { id: store } }
  const aisles = answered(visit, await api.GET('/food/stores/{id}/categories', { params }))
  if (aisles.length === 0) return { ...flat, noAisles: true }
  const categories = Object.fromEntries(catalog.names.map((one) => [one.name, one.categoryId]))
  const grouping = groupByStore(own, meals, aisles, categories)
  const groups = toExportGroups(grouping)
  return {
    ...shown,
    uncategorized: grouping.uncategorized.length,
    unordered: grouping.unordered.length,
    groups,
    text: formatGroupedAsTxt(groups),
    note: formatGroupedForAppleNotes(groups, today)
  }
}
