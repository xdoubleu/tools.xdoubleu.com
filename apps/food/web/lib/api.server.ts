import { answered, apiClient, type Visit } from '@platform/lib/api.server'
import type { components, paths } from './api'

export type Schemas = components['schemas']

/** Calls the API of Food for the visitor. */
export const foodApi = (visit: Visit) => apiClient<paths>(visit)

const PAGE = 200

/** Every recipe of the family, by name. */
export async function allRecipes(visit: Visit): Promise<Schemas['RecipeSummary'][]> {
  const recipes: Schemas['RecipeSummary'][] = []
  for (;;) {
    const params = { query: { limit: PAGE, offset: recipes.length } }
    const page = answered(visit, await foodApi(visit).GET('/food/recipes', { params }))
    recipes.push(...page.recipes)
    if (!page.more) return recipes
  }
}

/** The meal plans of the family; the API makes the first one. */
export const allPlans = async (visit: Visit) =>
  answered(visit, await foodApi(visit).GET('/food/plans'))

/** Refuses a form or address that no page of ours makes. */
export function refuse(status = 400): never {
  throw new Response(null, { status })
}
