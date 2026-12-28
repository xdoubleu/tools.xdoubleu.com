import type { Schemas } from './api.server'
import { EFFORTS, MEAL_TYPES } from './recipes/categories'

export interface RecipeFilter {
  search: string
  drafts: boolean
  mealType: string
  effort: string
}

/** Which recipes a page shows; its address says so. */
export const readFilter = (params: URLSearchParams): RecipeFilter => ({
  search: params.get('q')?.trim() ?? '',
  drafts: params.has('drafts'),
  mealType: params.get('type') ?? '',
  effort: params.get('effort') ?? ''
})

export const filterRecipes = (recipes: Schemas['RecipeSummary'][], filter: RecipeFilter) =>
  recipes.filter(
    ({ name, draft, mealType, effort }) =>
      name.toLowerCase().includes(filter.search.toLowerCase()) &&
      (!filter.drafts || draft) &&
      (!filter.mealType || filter.mealType === mealType) &&
      (!filter.effort || filter.effort === effort)
  )

/** The fields of the address that belong to a filter, without the empty ones. */
export const filterFields = ({ search, drafts, mealType, effort }: RecipeFilter) =>
  Object.entries({ q: search, drafts: drafts ? '1' : '', type: mealType, effort }).filter(
    ([, value]) => value
  )

const hrefOf = (filter: RecipeFilter) => {
  const params = new URLSearchParams(filterFields(filter))
  return params.size ? `/recipes?${params}` : '/recipes'
}

/** The filters as links; each turns its own on or off and keeps the others. */
export const filterChoices = (filter: RecipeFilter) => [
  {
    label: 'Drafts',
    active: filter.drafts,
    href: hrefOf({ ...filter, drafts: !filter.drafts })
  },
  ...MEAL_TYPES.map(({ value, label }) => ({
    label,
    active: filter.mealType === value,
    href: hrefOf({ ...filter, mealType: filter.mealType === value ? '' : value })
  })),
  ...EFFORTS.map(({ value, label }) => ({
    label,
    active: filter.effort === value,
    href: hrefOf({ ...filter, effort: filter.effort === value ? '' : value })
  }))
]
