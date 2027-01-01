import { render, screen } from '@testing-library/react'
import type { Book } from '../lib/library'
import { BookItem } from './BookItem'

const submit = vi.hoisted(() => vi.fn())
vi.mock('react-router', () => ({ useSubmit: () => submit }))

const entry: Book = {
  id: 'e-tombs',
  book: {
    id: 'c-tombs',
    title: 'The Tombs of Atuan',
    authors: ['Ursula K. Le Guin'],
    hasContent: false,
    pageCount: 200,
    series: { name: 'Earthsea', position: 2 }
  },
  status: 'currently-reading',
  tags: ['fantasy', 'own-physical'],
  formats: ['epub'],
  finishedAt: [],
  progressMode: 'pages',
  currentPage: 50,
  progressPercent: 25,
  addedAt: '2029-01-02T10:00:00Z'
}

describe('BookItem', () => {
  it('shows progress, series, tags and a favourite button', () => {
    render(<BookItem entry={entry} />)
    expect(screen.getByText('Earthsea #2')).toBeInTheDocument()
    expect(screen.getByText('fantasy')).toBeInTheDocument()
    expect(screen.getByText('50 of 200 pages')).toBeInTheDocument()
    expect(screen.getByRole('progressbar')).toHaveAttribute('aria-valuetext', '50 of 200 pages')
    const favourite = screen.getByRole('button', { name: 'Add to favourites' })
    expect(favourite).toHaveAttribute('value', '1')
    const form = favourite.closest('form')!
    expect(form.querySelector('input[name="intent"]')).toHaveValue('status')
    expect(form.querySelector('input[name="book"]')).toHaveValue('c-tombs')
    expect(form.querySelector('input[name="status"]')).toHaveValue('currently-reading')
    expect(form.querySelector('input[name="rating"]')).toHaveValue('0')
  })

  it('takes a favourite away when the book is one', () => {
    render(<BookItem entry={{ ...entry, tags: ['favourite'] }} />)
    const favourite = screen.getByRole('button', { name: 'Remove from favourites' })
    expect(favourite).toHaveAttribute('value', '')
    expect(favourite).toHaveAttribute('aria-pressed', 'true')
  })

  it('leaves the heart out when the card only chooses a book', () => {
    render(<BookItem entry={entry} allowFavourite={false} />)
    expect(screen.queryByRole('button', { name: /favourites/ })).not.toBeInTheDocument()
  })
})
