import { fireEvent, render, screen } from '@testing-library/react'
import type { Book } from '../lib/library'
import { CompleteForm } from './CompleteForm'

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
  rating: 3,
  addedAt: '2029-01-02T10:00:00Z'
}

describe('CompleteForm', () => {
  it('picks a rating with stars and submits with the favourite state', () => {
    render(<CompleteForm entry={entry} />)
    expect(screen.getByRole('radio', { name: 'Rate 3 stars' })).toBeChecked()
    expect(screen.getByRole('radio', { name: 'No rating' })).not.toBeChecked()
    expect(screen.getByLabelText('A favourite')).toBeChecked()
    const form = screen.getByRole('button', { name: 'Completed' }).closest('form')!
    expect(form.querySelector('input[name="intent"]')).toHaveValue('status')
    expect(form.querySelector('input[name="book"]')).toHaveValue('c-tombs')
    expect(form.querySelector('input[name="status"]')).toHaveValue('read')
    expect(document.querySelector('select[name="rating"]')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('radio', { name: 'Rate 5 stars' }))
    expect(screen.getByRole('radio', { name: 'Rate 5 stars' })).toBeChecked()
  })

  it('starts with no rating and no favourite when the book has neither', () => {
    render(<CompleteForm entry={{ ...entry, rating: undefined, tags: [] }} />)
    expect(screen.getByRole('radio', { name: 'No rating' })).toBeChecked()
    expect(screen.getByLabelText('A favourite')).not.toBeChecked()
  })
})
