import { text } from '@platform/lib/forms'
import type { Schemas } from './api.server'
import { itemOf, linesOf, nameKey, readLines, type Line } from './lines'
import type { Meal } from './plan'

type Recipe = Schemas['RecipeSummary']

export const KINDS = [
  { value: 'recipe', label: 'Recipe' },
  { value: 'items', label: 'Custom' },
  { value: 'event', label: 'Event' }
] as const

export type Kind = (typeof KINDS)[number]['value']

export const readKind = (value: string | null) => KINDS.find((one) => one.value === value)?.value

export const kindOf = ({ recipeId, event }: Meal): Kind =>
  recipeId ? 'recipe' : event ? 'event' : 'items'

/** A meal as it is in the form. */
export interface MealDraft {
  /** The recipe that was planned; it stays when its name does. */
  recipeId: string
  recipe: string
  servings: string
  lines: Line[]
  /** What an event is, a line for each part. */
  event: string
}

export const NEW_MEAL: MealDraft = { recipeId: '', recipe: '', servings: '1', lines: [], event: '' }

/** A recipe as it is picked in the form. */
export interface RecipeChoice {
  recipeId: string
  recipe: string
  servings: string
}

type NamedRecipe = Pick<RecipeChoice, 'recipeId' | 'recipe'>

export const choiceOf = ({ recipeId, recipe, servings }: MealDraft): RecipeChoice => ({
  recipeId,
  recipe,
  servings
})

export const mealDraftOf = (meal: Meal): MealDraft => ({
  recipeId: meal.recipeId,
  recipe: meal.recipeName,
  servings: String(meal.servings),
  lines: linesOf(meal.items),
  event: meal.items.map(({ name }) => name).join('\n')
})

export const readMealDraft = (form: FormData): MealDraft => ({
  recipeId: text(form, 'recipeId'),
  recipe: text(form, 'recipe'),
  servings: text(form, 'servings'),
  lines: readLines(form),
  event: text(form, 'event')
})

/** The recipe someone typed the name of; a part is enough when only one has it. */
function findRecipe(recipes: Recipe[], { recipe, recipeId }: NamedRecipe) {
  const typed = nameKey(recipe)
  if (!typed) return undefined
  const exact = recipes.filter(({ name }) => nameKey(name) === typed)
  if (exact.length > 0) return exact.find(({ id }) => id === recipeId) ?? exact[0]
  const close = recipes.filter(({ name }) => nameKey(name).includes(typed))
  return close.length === 1 ? close[0] : undefined
}

/** The recipe a choice names, if it names one. */
export const recipeFor = (recipes: Recipe[], choice: RecipeChoice) => findRecipe(recipes, choice)

/** The same choice with another recipe typed in, and the recipe that it names. */
export function chooseRecipe(
  recipes: Recipe[],
  choice: RecipeChoice,
  recipe: string
): RecipeChoice {
  const found = findRecipe(recipes, { recipeId: choice.recipeId, recipe })
  return { ...choice, recipe, recipeId: found?.id ?? '' }
}

type Content = Schemas['MealContent']
type Filled = { content: Content; error?: undefined }
type Missing = { error: string }

/** What the API gets of the form, or what is still missing. */
export function mealContent(kind: Kind, draft: MealDraft, recipes: Recipe[]): Filled | Missing {
  if (kind === 'recipe') {
    const recipe = findRecipe(recipes, draft)
    if (!recipe) {
      return {
        error: draft.recipe
          ? `No recipe is called “${draft.recipe}”. Pick one from the list, or use Custom.`
          : 'Pick a recipe.'
      }
    }
    const servings = Number(draft.servings)
    return { content: { recipeId: recipe.id, servings, items: [], event: false } }
  }
  const event = kind === 'event'
  const lines = draft.event.split('\n').flatMap((line) => line.trim() || [])
  const items = event
    ? lines.map((name) => ({ name, amount: 0, unit: '' }))
    : draft.lines.map(itemOf)
  if (items.length === 0) return { error: 'Fill in at least one line.' }
  return { content: { recipeId: '', servings: 1, items, event } }
}
