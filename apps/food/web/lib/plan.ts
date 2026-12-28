import { formatCustomItemLabel } from '@/lib/customItems'
import type { Schemas } from './api.server'

export type Meal = Schemas['Meal']
export type Slot = Meal['slot']

export const SLOTS: readonly Slot[] = ['breakfast', 'noon', 'evening']

/** Instead of one slot: the meal fills the whole day. */
export const WHOLE_DAY = 'day'

export const SLOT_LABELS: Record<Slot, string> = {
  breakfast: 'Breakfast',
  noon: 'Noon',
  evening: 'Evening'
}

export const DAYS_SHOWN = 7

/** Where in which plan someone is; every page about a meal has it in its address. */
export interface Place {
  plan: string
  /** The first day that the plan showed, to go back to. */
  from: string
  day: string
}

/** The plan as it was, at the day of a meal. */
export const planHref = ({ plan, from, day }: Place) =>
  `/?${new URLSearchParams({ plan, from })}#day-${day}`

export const addMealHref = ({ plan, from, day }: Place, slot: string) =>
  `/plan/add?${new URLSearchParams({ plan, from, day, slot })}`

export const mealHref = ({ plan, from, day }: Place, meal: string) =>
  `/plan/meals/${meal}?${new URLSearchParams({ plan, from, day })}`

/** "2 l Milk" for a line of a meal without a recipe. */
const itemLabel = ({ name, amount, unit }: Schemas['Item']) =>
  formatCustomItemLabel({ name, amount: amount ? String(amount) : '', unit })

export const mealName = ({ recipeId, recipeName, items }: Meal) =>
  recipeId ? recipeName : items.map(itemLabel).join(', ')
