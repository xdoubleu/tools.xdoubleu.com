import type { Schemas } from './api.server'
import { parseFraction } from './recipes/parseFraction'
import { toFraction } from './recipes/fractions'

/** One line of ingredients or items, as it is in a form. */
export interface Line {
  name: string
  amount: string
  unit: string
  group: string
  alternative: string
  category: string
  newCategory: string
}

const EMPTY: Line = {
  name: '',
  amount: '',
  unit: '',
  group: '',
  alternative: '',
  category: '',
  newCategory: ''
}

/** Lines to add to without a script. */
const SPARE = 4

export const withSpare = (lines: Line[]) => [...lines, ...Array<Line>(SPARE).fill(EMPTY)]

// The database keeps four decimals, so ⅓ comes back as 0.3333.
const EXACT = 0.0001

/** An amount as people write it: "1½", and "" when it doesn't matter how much. */
function amountText(amount: number): string {
  if (!amount) return ''
  const fraction = toFraction(amount)
  return Math.abs(parseFraction(fraction) - amount) < EXACT ? fraction : String(amount)
}

export const nameKey = (name: string) => name.trim().toLowerCase()

type Known = Schemas['Item'] & Partial<Schemas['Ingredient']>

/** The lines of what is saved, with the category that goes with each name. */
export function linesOf(items: Known[], names: Schemas['ItemName'][]): Line[] {
  const categories = new Map(names.map((one) => [one.name, one.categoryId]))
  return items.map(({ name, amount, unit, group = '', alternative = '' }) => ({
    ...EMPTY,
    name,
    amount: amountText(amount),
    unit,
    group,
    alternative,
    category: categories.get(nameKey(name)) ?? ''
  }))
}

/** The lines a form sent, without the empty ones. */
export function readLines(form: FormData): Line[] {
  const column = (key: string) => form.getAll(key).map((value) => String(value).trim())
  const columns = {
    amount: column('amount'),
    unit: column('unit'),
    group: column('group'),
    alternative: column('alternative'),
    category: column('category'),
    newCategory: column('newCategory')
  }
  return column('item')
    .map((name, i) => ({
      name,
      amount: columns.amount[i] ?? '',
      unit: columns.unit[i] ?? '',
      group: columns.group[i] ?? '',
      alternative: columns.alternative[i] ?? '',
      category: columns.category[i] ?? '',
      newCategory: columns.newCategory[i] ?? ''
    }))
    .filter(({ name, amount, unit }) => name || amount || unit)
}

/** What the API gets of a line. */
export const itemOf = ({ name, amount, unit }: Line) => ({
  name,
  amount: parseFraction(amount.replace(',', '.')),
  unit
})

/** An amount to cook with: to the nearest fraction, as "66.6667" is no use in a kitchen. */
export function cookingAmount(amount: number): string {
  const fraction = toFraction(amount)
  return fraction === '0' ? amountText(amount) : fraction
}
