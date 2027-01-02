import { fireEvent, render, screen } from '@testing-library/react'
import { MealForm } from './MealForm'
import type { Schemas } from '../lib/api.server'
import { NEW_MEAL } from '../lib/mealForm'

const pasta: Schemas['RecipeSummary'] = {
  id: 'r1',
  name: 'Pasta',
  baseServings: 2,
  draft: false,
  mealType: 'main_meal',
  effort: 'low'
}
const soup: Schemas['RecipeSummary'] = {
  ...pasta,
  id: 'r2',
  name: 'Soup',
  draft: true,
  mealType: '',
  effort: ''
}
const recipes = [pasta, soup]
const names: Schemas['ItemName'][] = [{ name: 'Milk', excluded: false, mergedInto: '' }]
const suggestions: Schemas['Suggestion'][] = [
  { recipeId: 'r1', servings: 3, fresh: true },
  { recipeId: 'r2', servings: 1, fresh: false },
  { recipeId: 'gone', servings: 1, fresh: false }
]

interface FormOverrides {
  kind?: 'recipe' | 'items' | 'event'
  draft?: typeof NEW_MEAL
  suggestions?: Schemas['Suggestion'][]
  another?: boolean
}

function renderForm(overrides: FormOverrides = {}) {
  return render(
    <MealForm
      kind="recipe"
      draft={NEW_MEAL}
      recipes={recipes}
      names={names}
      suggestions={suggestions}
      another
      {...overrides}
    />
  )
}

const input = (name: string) => document.querySelector<HTMLInputElement>(`input[name="${name}"]`)!

describe('MealForm', () => {
  it('fills the form from a suggestion instead of planning at once', () => {
    const { container } = renderForm()
    expect(container).toBeInTheDocument()
    const button = screen.getByRole('button', { name: /Pasta/ })
    const suggestionForm = button.closest('form')!
    const submitted = vi.fn()
    suggestionForm.requestSubmit = submitted
    expect(document.querySelector('input[name="recipe"]')).toHaveValue('')
    expect(document.querySelector('input[name="servings"]')).toHaveValue(1)

    fireEvent.click(button)
    expect(document.querySelector('input[name="recipe"]')).toHaveValue('Pasta')
    expect(document.querySelector('input[name="servings"]')).toHaveValue(3)
    expect(input('recipeId').value).toBe('r1')
    expect(submitted).not.toHaveBeenCalled()
    expect(screen.queryByText(/is a draft/)).not.toBeInTheDocument()

    fireEvent.change(document.querySelector('input[name="servings"]')!, { target: { value: '5' } })
    expect(document.querySelector('input[name="servings"]')).toHaveValue(5)
  })

  it('warns while a draft recipe is being planned, and stops when another is typed', () => {
    renderForm()
    const recipe = document.querySelector('input[name="recipe"]')!
    fireEvent.change(recipe, { target: { value: 'Soup' } })
    expect(screen.getByText(/Soup is a draft/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Open recipe' })).toHaveAttribute('href', '/recipes/r2')
    expect(input('recipeId').value).toBe('r2')

    fireEvent.change(recipe, { target: { value: 'pas' } })
    expect(screen.queryByText(/is a draft/)).not.toBeInTheDocument()
    expect(input('recipeId').value).toBe('r1')

    fireEvent.change(recipe, { target: { value: 's' } })
    expect(input('recipeId').value).toBe('')
    expect(screen.queryByText(/is a draft/)).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Soup/ }))
    expect(screen.getByText(/Soup is a draft/)).toBeInTheDocument()
    expect(document.querySelector('input[name="recipe"]')).toHaveValue('Soup')
    expect(document.querySelector('input[name="servings"]')).toHaveValue(1)
  })

  it('warns from the start when changing a meal that is already a draft', () => {
    renderForm({
      draft: { ...NEW_MEAL, recipeId: 'r2', recipe: 'Soup', servings: '2' }
    })
    expect(document.querySelector('input[name="recipe"]')).toHaveValue('Soup')
    expect(document.querySelector('input[name="servings"]')).toHaveValue(2)
    expect(screen.getByText(/Soup is a draft/)).toBeInTheDocument()
  })

  it('adds another only when offered, and skips suggestions that are unknown', () => {
    renderForm({
      another: false,
      suggestions: [{ recipeId: 'missing', servings: 1, fresh: false }]
    })
    expect(screen.queryByRole('button', { name: 'Save and add another' })).not.toBeInTheDocument()
    expect(screen.queryByText('Suggestions')).not.toBeInTheDocument()
  })

  it('asks for more lines on custom items, and not on events', () => {
    const { unmount } = renderForm({ kind: 'items' })
    expect(screen.getByRole('button', { name: 'More lines' })).toBeInTheDocument()
    expect(screen.queryByText('Suggestions')).not.toBeInTheDocument()
    unmount()
    renderForm({ kind: 'event' })
    expect(screen.queryByRole('button', { name: 'More lines' })).not.toBeInTheDocument()
  })
})
