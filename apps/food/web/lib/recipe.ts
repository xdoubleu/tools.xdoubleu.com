import { text } from '@platform/lib/forms'
import type { Schemas } from './api.server'
import { itemOf, linesOf, readLines, type Line } from './lines'
import { EFFORTS, MEAL_TYPES } from './recipes/categories'

/** A recipe as it is in the form. */
export interface RecipeDraft {
  name: string
  baseServings: string
  batchServings: string
  draft: boolean
  mealType: string
  effort: string
  instructions: string
  lines: Line[]
}

export const NEW_RECIPE: RecipeDraft = {
  name: '',
  baseServings: '1',
  batchServings: '',
  draft: false,
  mealType: '',
  effort: '',
  instructions: '',
  lines: []
}

export const draftOf = (recipe: Schemas['Recipe'], names: Schemas['ItemName'][]): RecipeDraft => ({
  name: recipe.name,
  baseServings: String(recipe.baseServings),
  batchServings: String(recipe.batchServings ?? ''),
  draft: recipe.draft,
  mealType: recipe.mealType,
  effort: recipe.effort,
  instructions: recipe.instructions,
  lines: linesOf(recipe.ingredients, names)
})

export const readRecipe = (form: FormData): RecipeDraft => ({
  name: text(form, 'name'),
  baseServings: text(form, 'baseServings'),
  batchServings: text(form, 'batchServings'),
  draft: form.has('draft'),
  mealType: text(form, 'mealType'),
  effort: text(form, 'effort'),
  instructions: text(form, 'instructions'),
  lines: readLines(form)
})

type Choice<T> = { value: T }

const chosen = <T extends string>(choices: readonly Choice<T>[], value: string): T | '' =>
  choices.find((choice) => choice.value === value)?.value ?? ''

/** What the API gets of the form; it refuses what isn't right. */
export const recipeBody = (draft: RecipeDraft): Schemas['RecipeFields'] => ({
  name: draft.name,
  instructions: draft.instructions.replaceAll('\r', ''),
  baseServings: Number(draft.baseServings),
  ...(draft.batchServings && { batchServings: Number(draft.batchServings) }),
  draft: draft.draft,
  mealType: chosen(MEAL_TYPES, draft.mealType),
  effort: chosen(EFFORTS, draft.effort),
  ingredients: draft.lines.map((line) => ({
    ...itemOf(line),
    group: line.group,
    alternative: line.alternative
  }))
})
