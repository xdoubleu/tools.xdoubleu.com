import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { allRecipes, foodApi, refuse, type Schemas } from './api.server'
import { getCatalog, saveCategories } from './catalog.server'
import { readDay } from './days'
import { mealContent, type Kind, type MealDraft } from './mealForm'
import { SLOTS, type Place, type Slot } from './plan'

type Content = Schemas['MealContent']
type Moment = Schemas['Moment']

export const visitorToday = ({ request }: Visit) => todayIn(visitorTimeZone(request))

/** Which plan and day the address is about. */
export function placeOf({ request }: Visit): Place {
  const { searchParams } = new URL(request.url)
  const day = readDay(searchParams.get('day')) ?? refuse(404)
  return {
    plan: searchParams.get('plan') ?? refuse(404),
    from: readDay(searchParams.get('from')) ?? day,
    day
  }
}

export const slotNamed = (value: string | null): Slot =>
  SLOTS.find((slot) => slot === value) ?? refuse(404)

/** The meals of a plan, from one day up to and with another. */
export async function mealsBetween(visit: Visit, plan: string, [from, to]: [string, string]) {
  const params = { path: { id: plan }, query: { from, to } }
  return answered(visit, await foodApi(visit).GET('/food/plans/{id}/meals', { params }))
}

export const mealsOn = (visit: Visit, { plan, day }: Place) => mealsBetween(visit, plan, [day, day])

/** What the form of a meal needs: the recipes, or what custom items are called. */
export async function loadMealForm(visit: Visit) {
  const [recipes, catalog] = await Promise.all([allRecipes(visit), getCatalog(visit)])
  return { recipes, catalog }
}

type Answer = { response: Response }
type Save = (content: Content) => Promise<Answer[]>

/** Saves the form of a meal. Returns why that was refused, if it was. */
export async function saveMeal(visit: Visit, kind: Kind, draft: MealDraft, save: Save) {
  const read = mealContent(kind, draft, await allRecipes(visit))
  if (read.error !== undefined) return read.error
  const answers = await save(read.content)
  if (answers.some(({ response }) => response.status === 422)) {
    return 'Could not save the meal. Every line needs a name, and no number can be below zero.'
  }
  for (const answer of answers) accepted(visit, answer)
  if (kind === 'items') await saveCategories(visit, draft.lines, await getCatalog(visit))
  return undefined
}

export const addMeal = (visit: Visit, { plan, day }: Place, slot: Slot, content: Content) =>
  foodApi(visit).POST('/food/plans/{id}/meals', {
    params: { path: { id: plan } },
    body: { ...content, day, slot }
  })

export async function removeMeal(visit: Visit, plan: string, meal: string) {
  const params = { path: { id: plan, meal } }
  accepted(visit, await foodApi(visit).DELETE('/food/plans/{id}/meals/{meal}', { params }))
}

/** Puts the meal in every slot of the day, instead of what was there. */
export async function fillDay(visit: Visit, place: Place, content: Content) {
  const before = await mealsOn(visit, place)
  const answers = []
  for (const slot of SLOTS) {
    const answer = await addMeal(visit, place, slot, content)
    answers.push(answer)
    // The old meals only go once the new ones are there.
    if (!answer.response.ok) return answers
  }
  for (const { id } of before) await removeMeal(visit, place.plan, id)
  return answers
}

async function moveMeal(visit: Visit, path: MealPath, body: Moment) {
  const params = { path }
  accepted(
    visit,
    await foodApi(visit).PUT('/food/plans/{id}/meals/{meal}/moment', { params, body })
  )
}

type MealPath = { id: string; meal: string }

/**
 * Moves one meal to another moment. Swapping exchanges everything planned at the two
 * moments instead.
 */
export async function placeMeal(visit: Visit, path: MealPath, to: Moment, swap: boolean) {
  if (!swap) return moveMeal(visit, path, to)
  const { plan, day } = placeOf(visit)
  const here = await mealsOn(visit, placeOf(visit))
  const there = await mealsBetween(visit, plan, [to.day, to.day])
  const { slot } = here.find(({ id }) => id === path.meal) ?? refuse(404)
  if (to.day === day && to.slot === slot) return
  for (const one of here.filter((meal) => meal.slot === slot)) {
    await moveMeal(visit, { id: plan, meal: one.id }, to)
  }
  for (const one of there.filter((meal) => meal.slot === to.slot)) {
    await moveMeal(visit, { id: plan, meal: one.id }, { day, slot })
  }
}
