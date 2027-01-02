import { fireEvent, render, screen } from '@testing-library/react'
import type { View } from '../lib/library'
import { LibraryFilters } from './LibraryFilters'

const submit = vi.hoisted(() => vi.fn<(form: HTMLFormElement, options: unknown) => void>())
vi.mock('react-router', () => ({ useSubmit: () => submit }))

const view: View = {
  shelf: 'all',
  tag: ['fantasy'],
  owned: [],
  format: ['epub'],
  kobo: [],
  sort: '',
  desc: false,
  table: false,
  page: 1
}

beforeEach(() => submit.mockReset())

describe('LibraryFilters', () => {
  it('offers several values per list, checked from the address', () => {
    render(<LibraryFilters view={view} tags={['fantasy', 'sci-fi']} />)
    expect(screen.getByLabelText('EPUB')).toBeChecked()
    expect(screen.getByLabelText('PDF')).not.toBeChecked()
    expect(screen.getByLabelText('KEPUB')).not.toBeChecked()
    expect(screen.getByLabelText('fantasy')).toBeChecked()
    expect(screen.getByLabelText('sci-fi')).not.toBeChecked()
    expect(screen.getByLabelText('Printed')).not.toBeChecked()
    expect(screen.getByLabelText('Digital')).not.toBeChecked()
    expect(document.querySelectorAll('input[name="format"]')).toHaveLength(3)
    expect(screen.getByRole('link', { name: 'Clear' })).toHaveAttribute('href', '/library')
  })

  it('applies filters at once on change, keeping the shelf', () => {
    render(<LibraryFilters view={view} tags={['fantasy', 'sci-fi']} />)
    fireEvent.click(screen.getByLabelText('PDF'))
    expect(submit).toHaveBeenCalledTimes(1)
    const [form, options] = submit.mock.calls[0]
    expect(form).toBeInstanceOf(HTMLFormElement)
    expect(options).toEqual({ preventScrollReset: true })
    expect(form.elements.namedItem('shelf')).toHaveValue('all')
    expect(form.querySelectorAll('input[name="format"]')).toHaveLength(3)
  })

  it('still submits with Show when a script is not needed', () => {
    submit.mockImplementationOnce((form, options) => {
      expect(options).toEqual({ replace: true, preventScrollReset: true })
      expect(form).toBeInstanceOf(HTMLFormElement)
    })
    render(<LibraryFilters view={view} tags={['fantasy']} />)
    fireEvent.click(screen.getByRole('button', { name: 'Show' }))
    expect(submit).toHaveBeenCalledTimes(1)
  })

  it('keeps the panel closed when nothing is filtered', () => {
    render(<LibraryFilters view={{ ...view, tag: [], format: [] }} tags={['fantasy']} />)
    expect(screen.getByText('Filter and sort').closest('details')).not.toHaveAttribute('open')
    expect(screen.queryByRole('link', { name: 'Clear' })).not.toBeInTheDocument()
  })
})
