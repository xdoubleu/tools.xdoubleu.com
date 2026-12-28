import { answered, type Visit } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { allPlans, foodApi, type Schemas } from './api.server'
import { getNames } from './names.server'
import { nameKey } from './lines'
import {
  formatAsTxt,
  formatForAppleNotes,
  prepareForExport,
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
function ownItems(items: Schemas['ShoppingItem'][], names: Schemas['ItemName'][]): ShoppingItem[] {
  const merged = new Map(names.map((one) => [one.name, one.mergedInto]))
  return items.map(({ name, amount, unit }) => ({
    name: merged.get(nameKey(name)) || name,
    amount: String(amount),
    unit
  }))
}

/** The whole list to shop with. */
export async function loadExport(visit: Visit) {
  const [shopping, names, meals] = await Promise.all([
    foodApi(visit).GET('/food/shopping'),
    getNames(visit),
    plannedItems(visit)
  ])
  const own = ownItems(answered(visit, shopping), names)
  const today = new Date(`${todayIn(visitorTimeZone(visit.request))}T12:00`)
  return {
    items: prepareForExport(own, meals),
    text: formatAsTxt(own, meals),
    note: formatForAppleNotes(own, meals, today)
  }
}
