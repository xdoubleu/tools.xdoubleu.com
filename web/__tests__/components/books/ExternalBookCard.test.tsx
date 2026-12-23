import { create } from '@bufbuild/protobuf'
import { render, screen } from '@testing-library/react'

type AddSeriesButtonProps = { name: string }
vi.mock('@/components/books/SeriesActions', () => ({
  AddSeriesButton: ({ name }: AddSeriesButtonProps) => <button>Add series {name}</button>
}))

import ExternalBookCard from '@/components/books/ExternalBookCard'
import { ExternalBookResultSchema } from '@/lib/gen/books/v1/library_pb'

const fakeBook = create(ExternalBookResultSchema, {
  provider: 'hardcover',
  providerId: '9780134190440',
  title: 'The Go Programming Language',
  authors: ['Alan Donovan', 'Brian Kernighan'],
  isbn13: '9780134190440',
  coverUrl: '',
  description: ''
})

describe('ExternalBookCard', () => {
  it('renders title and authors', () => {
    render(<ExternalBookCard book={fakeBook} />)
    expect(screen.getByText('The Go Programming Language')).toBeInTheDocument()
    expect(screen.getByText('Alan Donovan, Brian Kernighan')).toBeInTheDocument()
  })

  it('shows the provider as a badge', () => {
    render(<ExternalBookCard book={fakeBook} />)
    expect(screen.getByText('Hardcover')).toBeInTheDocument()
  })

  it('links to the external detail page', () => {
    render(<ExternalBookCard book={fakeBook} />)
    expect(screen.getByRole('link')).toHaveAttribute(
      'href',
      '/books/external/hardcover/9780134190440'
    )
  })

  it('falls back to the raw provider string for unknown providers', () => {
    const other = create(ExternalBookResultSchema, { ...fakeBook, provider: 'unknownprovider' })
    render(<ExternalBookCard book={other} />)
    expect(screen.getByText('unknownprovider')).toBeInTheDocument()
  })

  it('omits the author line when there are no authors', () => {
    const noAuthors = create(ExternalBookResultSchema, { ...fakeBook, authors: [] })
    render(<ExternalBookCard book={noAuthors} />)
    expect(screen.queryByText('Alan Donovan, Brian Kernighan')).not.toBeInTheDocument()
  })

  it('renders as a non-clickable card when providerId is empty', () => {
    const noProviderId = create(ExternalBookResultSchema, { ...fakeBook, providerId: '' })
    render(<ExternalBookCard book={noProviderId} />)
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(screen.getByText('The Go Programming Language')).toBeInTheDocument()
  })
})

describe('ExternalBookCard series', () => {
  const inSeries = create(ExternalBookResultSchema, { ...fakeBook, seriesName: 'Go' })

  it('offers the whole series next to the link', () => {
    render(<ExternalBookCard book={inSeries} />)
    expect(screen.getByRole('button', { name: 'Add series Go' })).toBeInTheDocument()
  })

  it('offers it on a card without a detail page too', () => {
    render(
      <ExternalBookCard book={create(ExternalBookResultSchema, { ...inSeries, providerId: '' })} />
    )
    expect(screen.getByRole('button', { name: 'Add series Go' })).toBeInTheDocument()
  })

  it('offers nothing without a series', () => {
    render(<ExternalBookCard book={fakeBook} />)
    expect(screen.queryByRole('button')).toBeNull()
  })
})
