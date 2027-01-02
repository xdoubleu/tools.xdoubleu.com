import { fireEvent, render, screen } from '@testing-library/react'
import { WeekGrid } from './WeekGrid'
import type { Schemas } from '../lib/api.server'

const days = [
  '2029-12-28',
  '2029-12-29',
  '2029-12-30',
  '2029-12-31',
  '2030-01-01',
  '2030-01-02',
  '2030-01-03'
]
const pasta: Schemas['Meal'] = {
  id: 'm1',
  day: '2029-12-28',
  slot: 'noon',
  recipeId: 'r1',
  recipeName: 'Pasta',
  servings: 2,
  items: [],
  event: false
}
const bread: Schemas['Meal'] = {
  id: 'm2',
  day: '2029-12-29',
  slot: 'evening',
  recipeId: '',
  recipeName: '',
  servings: 1,
  items: [{ name: 'Bread', amount: 2, unit: 'big' }],
  event: true
}

function renderGrid() {
  return render(
    <WeekGrid
      plan="p1"
      from="2029-12-28"
      today="2029-12-28"
      days={days}
      meals={[pasta, bread]}
      drafts={['r1']}
    />
  )
}

const field = (form: HTMLFormElement, name: string) => {
  const found = form.elements.namedItem(name)
  if (!(found instanceof HTMLInputElement)) throw new Error(`No field ${name}`)
  return found
}

describe('WeekGrid', () => {
  it('shows the seven days as columns, with meals, badges and add links', () => {
    const { container } = renderGrid()
    expect(container.querySelector('[data-week-grid]')).toHaveClass('hidden', 'sm:block')
    expect(container.querySelectorAll('[data-day]')).toHaveLength(21)
    const cell = container.querySelector('[data-day="2029-12-28"][data-slot="noon"]')!
    expect(cell).toHaveTextContent('Pasta')
    expect(cell).toHaveTextContent('2 servings')
    expect(cell).toHaveTextContent('Draft')
    expect(screen.getByRole('link', { name: 'Pasta 2 servings' })).toHaveAttribute(
      'href',
      '/recipes/r1?servings=2'
    )
    expect(screen.getByRole('link', { name: 'Change Pasta' })).toHaveAttribute(
      'href',
      '/plan/meals/m1?plan=p1&from=2029-12-28&day=2029-12-28'
    )
    expect(screen.getByRole('link', { name: 'Fill Fri 28/12/2029' })).toHaveAttribute(
      'href',
      '/plan/add?plan=p1&from=2029-12-28&day=2029-12-28&slot=day'
    )
    expect(screen.getByRole('link', { name: 'Add to Sat 29/12/2029, evening' })).toHaveAttribute(
      'href',
      '/plan/add?plan=p1&from=2029-12-28&day=2029-12-29&slot=evening'
    )
    const breadCell = container.querySelector('[data-day="2029-12-29"][data-slot="evening"]')!
    expect(breadCell).toHaveTextContent('2 big Bread')
    expect(breadCell).toHaveTextContent('Event')
    expect(breadCell).not.toHaveTextContent('Draft')
  })

  it('moves a dragged meal to another day and slot', () => {
    const { container } = renderGrid()
    const form = container.querySelector('form')!
    const submitted = vi.fn()
    form.requestSubmit = submitted
    const dataTransfer = { effectAllowed: '', dropEffect: '', setData: vi.fn() }
    const chip = screen.getByText('Pasta').closest('li')!
    fireEvent.dragStart(chip, { dataTransfer })
    expect(dataTransfer.setData).toHaveBeenCalledWith('text/plain', 'm1')
    expect(chip).toHaveClass('opacity-50')

    const target = container.querySelector('[data-day="2029-12-29"][data-slot="evening"]')!
    fireEvent.dragOver(target, { dataTransfer })
    expect(dataTransfer.dropEffect).toBe('move')
    expect(target).toHaveClass('border-accent')
    fireEvent.drop(target, { dataTransfer })

    expect(submitted).toHaveBeenCalledOnce()
    expect(field(form, 'meal').value).toBe('m1')
    expect(field(form, 'day').value).toBe('2029-12-29')
    expect(field(form, 'slot').value).toBe('evening')
    expect(field(form, 'plan').value).toBe('p1')
    expect(field(form, 'intent').value).toBe('move')
    expect(chip).not.toHaveClass('opacity-50')
  })

  it('ignores a drop on the meal’s own cell, and drags with the keyboard-free edit page otherwise', () => {
    const { container } = renderGrid()
    const form = container.querySelector('form')!
    const submitted = vi.fn()
    form.requestSubmit = submitted
    const same = container.querySelector('[data-day="2029-12-28"][data-slot="noon"]')!
    fireEvent.drop(same)
    expect(submitted).not.toHaveBeenCalled()

    const chip = screen.getByText('Pasta').closest('li')!
    fireEvent.dragStart(chip)
    fireEvent.dragOver(same)
    fireEvent.drop(same)
    expect(submitted).not.toHaveBeenCalled()

    fireEvent.dragEnd(chip)
    expect(chip).not.toHaveClass('opacity-50')
    const other = container.querySelector('[data-day="2029-12-29"][data-slot="noon"]')!
    fireEvent.drop(other)
    expect(submitted).not.toHaveBeenCalled()
  })

  it('highlights the target cell and clears it when the drag ends', () => {
    const { container } = renderGrid()
    const chip = screen.getByText('Pasta').closest('li')!
    const target = container.querySelector('[data-day="2029-12-29"][data-slot="noon"]')!
    fireEvent.dragStart(chip)
    fireEvent.dragOver(target)
    expect(target).toHaveClass('border-accent')
    fireEvent.dragEnd(chip)
    expect(target).not.toHaveClass('border-accent')
    fireEvent.dragOver(target)
    expect(target).not.toHaveClass('border-accent')
  })
})
