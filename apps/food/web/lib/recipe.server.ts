import { data, redirect, type LoaderFunctionArgs } from 'react-router'
import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { foodApi } from './api.server'
import { getNames } from './names.server'
import { readRecipe, recipeBody, type RecipeDraft } from './recipe'

/** What the form needs besides the recipe. */
export async function loadRecipeForm(visit: Visit) {
  const [names, units] = await Promise.all([
    getNames(visit),
    foodApi(visit).GET('/food/ingredient-units')
  ])
  return { names, units: answered(visit, units) }
}

/** The recipe of the address, for the number of people that it asks. */
export async function getRecipe(visit: LoaderFunctionArgs) {
  const { id = '' } = visit.params
  const servings = Number(new URL(visit.request.url).searchParams.get('servings'))
  const query = Number.isInteger(servings) && servings > 0 ? { servings } : {}
  const params = { path: { id }, query }
  return answered(visit, await foodApi(visit).GET('/food/recipes/{id}', { params }))
}

type Attempt = { draft: RecipeDraft; error?: string }

const REFUSED =
  'Could not save the recipe. It needs a name, every ingredient too, and no number can be below zero.'

/** Saves the form as a new recipe, or over the one with this ID. */
export async function saveRecipe(visit: Visit, id?: string) {
  const form = await visit.request.formData()
  const draft = readRecipe(form)
  if (text(form, 'intent') === 'more') return data<Attempt>({ draft })

  const api = foodApi(visit)
  const body = recipeBody(draft)
  const answer = id
    ? await api.PUT('/food/recipes/{id}', { params: { path: { id } }, body })
    : await api.POST('/food/recipes', { body })
  if (answer.response.status === 422) return data<Attempt>({ draft, error: REFUSED }, 400)
  accepted(visit, answer)
  return redirect(`/recipes/${id ?? answer.data?.id}`)
}
