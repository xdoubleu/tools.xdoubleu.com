import { render, screen, fireEvent } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import BookCard from '@/components/books/BookCard'
import { UserBookSchema, BookSchema } from '@/lib/gen/books/v1/library_pb'

vi.mock('@/components/books/BookProgressEditor', () => {
  return {
    default: function MockProgressEditor() {
      return <div role="progressbar" data-testid="progress-editor" />
    }
  }
})

type MockRatingStarsUserBook = { rating: number }

type MockRatingStarsProps = { userBook: MockRatingStarsUserBook }

vi.mock('@/components/books/BookRatingStars', () => {
  return {
    default: function MockRatingStars({ userBook }: MockRatingStarsProps) {
      return <div data-testid="rating-stars">{userBook.rating} stars</div>
    }
  }
})

vi.mock('@/components/books/BookFavouriteButton', () => {
  return {
    default: function MockFavButton() {
      return <div data-testid="favourite-button" />
    }
  }
})

type MockOfflineBadgeProps = { bookId: string }

vi.mock('@/components/books/OfflineBookBadge', () => {
  return {
    default: function MockOfflineBadge({ bookId }: MockOfflineBadgeProps) {
      return <span>offline:{bookId}</span>
    }
  }
})

type MockOwnershipUserBook = { tags: string[]; formats: string[] }

type MockOwnershipProps = {
  userBook: MockOwnershipUserBook
}

vi.mock('@/components/books/BookOwnershipToggles', () => {
  return {
    default: function MockOwnership({ userBook }: MockOwnershipProps) {
      return (
        <div data-testid="ownership-toggles">
          {userBook.tags.includes('own-physical') && <span>Physical</span>}
          {userBook.tags.includes('own-digital') && <span>Digital</span>}
          {userBook.formats.includes('pdf') && <span>PDF</span>}
          {userBook.formats.includes('epub') && <span>EPUB</span>}
        </div>
      )
    }
  }
})

type BookOverride = {
  bookId?: string
  status?: string
  tags?: string[]
  formats?: string[]
  progressMode?: string
  currentPage?: number
  progressPercent?: number
  rating?: number
  book?: ReturnType<typeof create<typeof BookSchema>>
}

function makeBook(overrides: BookOverride = {}) {
  return create(UserBookSchema, {
    id: 'ub-1',
    status: 'to-read',
    tags: [],
    formats: [],
    progressMode: 'pages',
    book: create(BookSchema, {
      title: 'Test Book',
      authors: ['Test Author']
    }),
    ...overrides
  })
}

describe('BookCard', () => {
  it('renders title and author', () => {
    render(<BookCard userBook={makeBook()} onSaved={vi.fn()} />)
    expect(screen.getByText('Test Book')).toBeInTheDocument()
    expect(screen.getByText('Test Author')).toBeInTheDocument()
  })

  it('shows the series line under the authors, only for a book in a series', () => {
    const { rerender } = render(<BookCard userBook={makeBook()} onSaved={vi.fn()} />)
    expect(screen.queryByTestId('book-series')).not.toBeInTheDocument()

    const inSeries = makeBook({
      book: create(BookSchema, {
        title: 'Annihilation',
        authors: ['Jeff VanderMeer'],
        seriesName: 'Southern Reach',
        seriesPosition: 1
      })
    })
    rerender(<BookCard userBook={inSeries} onSaved={vi.fn()} />)
    expect(screen.getByTestId('book-series')).toHaveTextContent('Southern Reach #1')
    expect(screen.getByText('Annihilation')).toBeInTheDocument()
  })

  it('shows whether the book is available offline', () => {
    render(<BookCard userBook={makeBook({ bookId: 'b-1' })} onSaved={vi.fn()} />)
    expect(screen.getByText('offline:b-1')).toBeInTheDocument()
  })

  it('renders a link to the book detail page', () => {
    render(<BookCard userBook={makeBook()} onSaved={vi.fn()} />)
    const link = screen.getByRole('link', { name: 'Test Book' })
    expect(link).toHaveAttribute('href', '/books/ub-1')
  })

  it('carries the search query into the detail link when provided', () => {
    render(<BookCard userBook={makeBook()} onSaved={vi.fn()} query="dune" />)
    const link = screen.getByRole('link', { name: 'Test Book' })
    expect(link).toHaveAttribute('href', '/books/ub-1?q=dune')
  })

  it('shows Physical badge when own-physical tag present', () => {
    render(<BookCard userBook={makeBook({ tags: ['own-physical'] })} onSaved={vi.fn()} />)
    expect(screen.getByText('Physical')).toBeInTheDocument()
  })

  it('shows Digital badge when own-digital tag present', () => {
    render(<BookCard userBook={makeBook({ tags: ['own-digital'] })} onSaved={vi.fn()} />)
    expect(screen.getByText('Digital')).toBeInTheDocument()
  })

  it('shows Kobo store badge when own-bol tag present', () => {
    render(<BookCard userBook={makeBook({ tags: ['own-bol'] })} onSaved={vi.fn()} />)
    expect(screen.getByText('Kobo store')).toBeInTheDocument()
  })

  it('shows PDF badge when formats includes pdf', () => {
    render(<BookCard userBook={makeBook({ formats: ['pdf'] })} onSaved={vi.fn()} />)
    expect(screen.getByText('PDF')).toBeInTheDocument()
  })

  it('shows EPUB badge when formats includes epub', () => {
    render(<BookCard userBook={makeBook({ formats: ['epub'] })} onSaved={vi.fn()} />)
    expect(screen.getByText('EPUB')).toBeInTheDocument()
  })

  it('shows progress editor for currently-reading books', () => {
    render(<BookCard userBook={makeBook({ status: 'currently-reading' })} onSaved={vi.fn()} />)
    expect(screen.getByTestId('progress-editor')).toBeInTheDocument()
  })

  it('links a readable book straight to the reader', () => {
    render(<BookCard userBook={makeBook({ formats: ['epub'] })} onSaved={vi.fn()} />)
    const read = screen.getByRole('link', { name: 'Read' })
    expect(read).toHaveAttribute('href', '/books/ub-1/read')
    expect(screen.getByRole('link', { name: 'Test Book' })).not.toContainElement(read)
  })

  it('labels the reader link Continue reading for an in-progress book', () => {
    render(
      <BookCard
        userBook={makeBook({ status: 'currently-reading', formats: ['pdf'] })}
        onSaved={vi.fn()}
      />
    )
    expect(screen.getByRole('link', { name: 'Continue reading' })).toHaveAttribute(
      'href',
      '/books/ub-1/read'
    )
  })

  it('hides the reader link when the book has no readable file', () => {
    render(<BookCard userBook={makeBook()} onSaved={vi.fn()} />)
    expect(screen.queryByRole('link', { name: 'Read' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Continue reading' })).not.toBeInTheDocument()
  })

  it('keeps every control outside the detail link so a near-miss cannot navigate', () => {
    render(
      <BookCard
        userBook={makeBook({ status: 'currently-reading', tags: ['own-physical'] })}
        onSaved={vi.fn()}
      />
    )
    const link = screen.getByRole('link', { name: 'Test Book' })
    expect(link).not.toContainElement(screen.getByTestId('progress-editor'))
    expect(link).not.toContainElement(screen.getByTestId('ownership-toggles'))
  })

  it('hides progress editor for non-reading books', () => {
    render(<BookCard userBook={makeBook({ status: 'to-read' })} onSaved={vi.fn()} />)
    expect(screen.queryByTestId('progress-editor')).not.toBeInTheDocument()
  })

  it('renders cover image when coverUrl present', () => {
    render(
      <BookCard
        userBook={makeBook({
          book: create(BookSchema, {
            title: 'Test Book',
            authors: ['Test Author'],
            coverUrl: 'http://example.com/cover.png'
          })
        })}
        onSaved={vi.fn()}
      />
    )
    expect(screen.getByAltText('Test Book')).toBeInTheDocument()
  })

  it('renders rating stars and favourite for a read book', () => {
    render(<BookCard userBook={makeBook({ status: 'read', rating: 3 })} onSaved={vi.fn()} />)
    expect(screen.getByTestId('rating-stars')).toBeInTheDocument()
    expect(screen.getByTestId('favourite-button')).toBeInTheDocument()
  })

  it('hides rating stars and favourite for a to-read book', () => {
    render(<BookCard userBook={makeBook({ status: 'to-read' })} onSaved={vi.fn()} />)
    expect(screen.queryByTestId('rating-stars')).not.toBeInTheDocument()
    expect(screen.queryByTestId('favourite-button')).not.toBeInTheDocument()
  })

  it('hides rating stars and favourite for a currently-reading book', () => {
    render(<BookCard userBook={makeBook({ status: 'currently-reading' })} onSaved={vi.fn()} />)
    expect(screen.queryByTestId('rating-stars')).not.toBeInTheDocument()
    expect(screen.queryByTestId('favourite-button')).not.toBeInTheDocument()
  })

  it('hides rating stars and favourite for a dropped book', () => {
    render(<BookCard userBook={makeBook({ status: 'dropped' })} onSaved={vi.fn()} />)
    expect(screen.queryByTestId('rating-stars')).not.toBeInTheDocument()
    expect(screen.queryByTestId('favourite-button')).not.toBeInTheDocument()
  })

  it('renders the ownership toggles', () => {
    render(<BookCard userBook={makeBook()} onSaved={vi.fn()} />)
    expect(screen.getByTestId('ownership-toggles')).toBeInTheDocument()
  })

  it('returns null when book is missing', () => {
    const ub = create(UserBookSchema, { id: 'ub-nobook', status: 'to-read', tags: [], formats: [] })
    const { container } = render(<BookCard userBook={ub} onSaved={vi.fn()} />)
    expect(container.firstChild).toBeNull()
  })

  it('shows status text for non-reading books', () => {
    render(<BookCard userBook={makeBook({ status: 'to-read' })} onSaved={vi.fn()} />)
    expect(screen.getByText('to read')).toBeInTheDocument()
  })

  it('shows status text for currently-reading books', () => {
    render(<BookCard userBook={makeBook({ status: 'currently-reading' })} onSaved={vi.fn()} />)
    expect(screen.getByText('currently reading')).toBeInTheDocument()
  })

  it('shows read-only tags', () => {
    render(<BookCard userBook={makeBook({ tags: ['sci-fi'] })} onSaved={vi.fn()} />)
    expect(screen.getByText('sci-fi')).toBeInTheDocument()
  })

  it('all badges shown together', () => {
    render(
      <BookCard
        userBook={makeBook({ tags: ['own-physical', 'own-digital'], formats: ['pdf', 'epub'] })}
        onSaved={vi.fn()}
      />
    )
    expect(screen.getByText('Physical')).toBeInTheDocument()
    expect(screen.getByText('Digital')).toBeInTheDocument()
    expect(screen.getByText('PDF')).toBeInTheDocument()
    expect(screen.getByText('EPUB')).toBeInTheDocument()
  })

  it('clicking ownership toggles does not throw', () => {
    render(<BookCard userBook={makeBook()} onSaved={vi.fn()} />)
    fireEvent.click(screen.getByTestId('ownership-toggles'))
  })

  it('clicking progress editor does not throw', () => {
    render(<BookCard userBook={makeBook({ status: 'currently-reading' })} onSaved={vi.fn()} />)
    fireEvent.click(screen.getByTestId('progress-editor'))
  })

  describe('description quick peek', () => {
    const withDescription = () =>
      makeBook({
        book: create(BookSchema, {
          title: 'Test Book',
          authors: ['Test Author'],
          description: 'A gripping tale.'
        })
      })

    it('has no toggle unless enabled', () => {
      render(<BookCard userBook={withDescription()} onSaved={vi.fn()} />)
      expect(screen.queryByRole('button', { name: 'Show description' })).not.toBeInTheDocument()
    })

    it('has no toggle for a book without a description', () => {
      render(<BookCard userBook={makeBook()} onSaved={vi.fn()} showDescriptionToggle />)
      expect(screen.queryByRole('button', { name: 'Show description' })).not.toBeInTheDocument()
    })

    it('shows and hides the description outside the detail link', () => {
      render(<BookCard userBook={withDescription()} onSaved={vi.fn()} showDescriptionToggle />)
      expect(screen.queryByText('A gripping tale.')).not.toBeInTheDocument()

      const toggle = screen.getByRole('button', { name: 'Show description' })
      expect(toggle).toHaveAttribute('aria-expanded', 'false')
      fireEvent.click(toggle)

      const description = screen.getByText('A gripping tale.')
      expect(screen.getByRole('link', { name: 'Test Book' })).not.toContainElement(description)
      const hide = screen.getByRole('button', { name: 'Hide description' })
      expect(hide).toHaveAttribute('aria-expanded', 'true')

      fireEvent.click(hide)
      expect(screen.queryByText('A gripping tale.')).not.toBeInTheDocument()
    })
  })
})
