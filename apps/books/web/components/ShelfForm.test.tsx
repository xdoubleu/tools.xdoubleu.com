import { render, screen } from '@testing-library/react'
import type { Book } from '../lib/library'
import { ShelfForm } from './ShelfForm'

const entry: Book = {
  id: 'e-tombs',
  book: { id: 'c-tombs', title: 'The Tombs of Atuan', authors: [], hasContent: false },
  status: 'currently-reading',
  tags: ['favourite'],
  formats: [],
  finishedAt: [],
  progressMode: 'pages',
  currentPage: 50,
  progressPercent: 25,
  rating: 4,
  addedAt: '2029-01-02T10:00:00Z'
}

describe('ShelfForm', () => {
  it('moves to any shelf in one tap', () => {
    render(<ShelfForm entry={entry} shelves={['Holiday']} />)
    expect(screen.getByRole('button', { name: 'Currently reading' })).toHaveAttribute(
      'aria-pressed',
      'true'
    )
    for (const label of ['Want to read', 'Currently reading', 'Read', 'Dropped', 'Holiday']) {
      const button = screen.getByRole('button', { name: label })
      expect(button).toHaveAttribute('name', 'status')
      expect(button.closest('form')?.querySelector('input[name="book"]')).toHaveValue('c-tombs')
    }
    expect(screen.getByRole('button', { name: 'Read' })).toHaveAttribute('value', 'read')
    expect(screen.queryByRole('combobox', { name: 'Shelf' })).not.toBeInTheDocument()
  })

  it('still makes a new shelf', () => {
    render(<ShelfForm entry={entry} shelves={[]} />)
    expect(screen.getByLabelText('Name of a new shelf')).toHaveAttribute('name', 'new-shelf')
    expect(screen.getByRole('button', { name: 'Move' }).closest('form')).toHaveAttribute(
      'data-keep-place'
    )
  })
})
