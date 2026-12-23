import type React from 'react'
import { render, screen, fireEvent, within } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { UserBookSchema, BookSchema } from '@/lib/gen/books/v1/library_pb'
import BooksTable from '@/components/books/BooksTable'
import { LibraryTableControls } from '@/components/books/BooksTableToolbar'
import { useLibraryTableState } from '@/components/books/useLibraryTableState'

type MockRatingStarsUserBook = { rating: number }

type MockRatingStarsProps = { userBook: MockRatingStarsUserBook }

vi.mock('@/components/books/BookRatingStars', () => {
  return {
    default: function MockRatingStars({ userBook }: MockRatingStarsProps) {
      return <div data-testid="rating-stars" data-rating={userBook.rating} />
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

vi.mock('@/components/books/BookOwnershipToggles', () => {
  return {
    default: function MockOwnershipToggles() {
      return <div data-testid="ownership-toggles" />
    }
  }
})

vi.mock('@/components/books/BookRemoveAction', () => {
  return {
    default: function MockRemoveAction() {
      return <div data-testid="remove-action" />
    }
  }
})

vi.mock('@/hooks/useBooks', () => ({
  useUpdateBookStatus: () => vi.fn(),
  useSetBookTag: () => vi.fn()
}))

vi.mock('swr', () => ({
  mutate: vi.fn()
}))

function makeBook(id: string, title: string, author = 'Author', overrides = {}) {
  return create(UserBookSchema, {
    id,
    status: 'to-read',
    tags: [],
    formats: [],
    addedAt: '2024-01-01T00:00:00Z',
    book: create(BookSchema, { title, authors: [author], pageCount: 300 }),
    ...overrides
  })
}

beforeEach(() => {
  localStorage.clear()
})

// BooksLibrary owns the table state and renders the toolbar; mirror that here.
function TableHarness(props: Omit<React.ComponentProps<typeof BooksTable>, 'state'>) {
  const state = useLibraryTableState()
  return (
    <>
      <LibraryTableControls state={state} />
      <BooksTable {...props} state={state} />
    </>
  )
}

// BooksTable renders a mobile-first card list (`sm:hidden`) *and* the desktop
// table; jsdom can't apply responsive hiding, so table-behaviour tests scope
// their queries to the table.
function withinTable() {
  return within(screen.getByRole('table'))
}

describe('BooksTable', () => {
  it('renders a table with all column headers', () => {
    render(<TableHarness books={[]} knownShelves={[]} knownTags={[]} />)
    expect(screen.getByRole('table')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Title' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Author' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Pages' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'ISBN' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Rating' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'Owned' })).toBeInTheDocument()
  })

  it('renders isbn13 value in the ISBN column', () => {
    const book = create(UserBookSchema, {
      id: '1',
      status: 'to-read',
      tags: [],
      formats: [],
      addedAt: '2024-01-01T00:00:00Z',
      book: create(BookSchema, {
        title: 'Dune',
        authors: ['Frank Herbert'],
        pageCount: 300,
        isbn13: '9780441013593'
      })
    })
    render(<TableHarness books={[book]} knownShelves={[]} knownTags={[]} />)
    expect(screen.getByText('ISBN 9780441013593')).toBeInTheDocument()
  })

  it('renders ownership toggles for each book row', () => {
    const books = [makeBook('1', 'Dune'), makeBook('2', 'Hyperion')]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    expect(withinTable().getAllByTestId('ownership-toggles')).toHaveLength(2)
  })

  it('renders a remove action for each book row', () => {
    const books = [makeBook('1', 'Dune'), makeBook('2', 'Hyperion')]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    expect(screen.getAllByTestId('remove-action')).toHaveLength(2)
  })

  it('renders books in rows', () => {
    const books = [makeBook('1', 'Dune', 'Frank Herbert'), makeBook('2', 'Hyperion')]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    const table = withinTable()
    expect(table.getByText('Dune')).toBeInTheDocument()
    expect(table.getByText('Hyperion')).toBeInTheDocument()
    expect(table.getByText('Frank Herbert')).toBeInTheDocument()
  })

  it('shows empty message when no books', () => {
    render(<TableHarness books={[]} knownShelves={[]} knownTags={[]} />)
    expect(withinTable().getByText('No books match the current filters.')).toBeInTheDocument()
  })

  it('title links to the book detail page', () => {
    const books = [makeBook('abc', 'Dune')]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    // The cover and the title both link to the book.
    for (const link of screen.getAllByRole('link', { name: 'Dune' })) {
      expect(link).toHaveAttribute('href', '/books/abc')
    }
  })

  it('author links to the author page', () => {
    const books = [makeBook('1', 'Dune', 'Frank Herbert')]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    const link = screen.getByRole('link', { name: 'Frank Herbert' })
    expect(link).toHaveAttribute('href', '/books/author/Frank%20Herbert')
  })

  it('sorts by title asc when Title header is clicked once', () => {
    const books = [makeBook('z', 'Zebra'), makeBook('a', 'Aardvark')]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Title' }))
    const cells = screen.getAllByRole('cell')
    const titles = cells.map((c) => c.textContent).filter((t) => t === 'Aardvark' || t === 'Zebra')
    expect(titles[0]).toBe('Aardvark')
  })

  it('sorts by title desc when Title header is clicked twice', () => {
    const books = [makeBook('a', 'Aardvark'), makeBook('z', 'Zebra')]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Title' }))
    fireEvent.click(screen.getByRole('button', { name: 'Title' }))
    const cells = screen.getAllByRole('cell')
    const titles = cells.map((c) => c.textContent).filter((t) => t === 'Aardvark' || t === 'Zebra')
    expect(titles[0]).toBe('Zebra')
  })

  it('shows pagination when books exceed page size', () => {
    const books = Array.from({ length: 25 }, (_, i) => makeBook(`b${i}`, `Book ${i}`))
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    expect(screen.getByText('1 / 2')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled()
  })

  it('hides pagination when books fit on one page', () => {
    const books = [makeBook('1', 'One')]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    expect(screen.queryByRole('button', { name: 'Next' })).not.toBeInTheDocument()
  })

  it('navigates to next page and back with Prev', () => {
    const books = Array.from({ length: 25 }, (_, i) => makeBook(`b${i}`, `Book ${i}`))
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Next' }))
    expect(screen.getByText('2 / 2')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Prev' }))
    expect(screen.getByText('1 / 2')).toBeInTheDocument()
  })

  it('caps rendered authors and shows a "+N more" indicator for books with many authors', () => {
    const book = create(UserBookSchema, {
      id: '1',
      status: 'to-read',
      tags: [],
      formats: [],
      addedAt: '2024-01-01T00:00:00Z',
      book: create(BookSchema, {
        title: 'Anthology',
        authors: ['Author One', 'Author Two', 'Author Three', 'Author Four'],
        pageCount: 300
      })
    })
    render(<TableHarness books={[book]} knownShelves={[]} knownTags={[]} />)

    expect(screen.getByRole('link', { name: 'Author One' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Author Two' })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Author Three' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Author Four' })).not.toBeInTheDocument()
    expect(screen.getByText('+2 more')).toBeInTheDocument()
  })

  it('sorts by author asc when Author header is clicked', () => {
    const books = [makeBook('1', 'Book A', 'Zoe'), makeBook('2', 'Book B', 'Alice')]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Author' }))
    const cells = screen.getAllByRole('cell')
    const authors = cells.map((c) => c.textContent).filter((t) => t === 'Alice' || t === 'Zoe')
    expect(authors[0]).toBe('Alice')
  })

  it('sorts by pages asc when Pages header is clicked', () => {
    const books = [
      makeBook('1', 'Big Book', 'A', {
        book: create(BookSchema, { title: 'Big Book', authors: ['A'], pageCount: 500 })
      }),
      makeBook('2', 'Short Book', 'B', {
        book: create(BookSchema, { title: 'Short Book', authors: ['B'], pageCount: 100 })
      })
    ]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Pages' }))
    const cells = screen.getAllByRole('cell')
    const pages = cells.map((c) => c.textContent).filter((t) => t === '500' || t === '100')
    expect(pages[0]).toBe('100')
  })

  it('sorts by rating when Rating header is clicked', () => {
    const books = [
      makeBook('1', 'High', 'A', { rating: 5 }),
      makeBook('2', 'Low', 'B', { rating: 1 })
    ]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Rating' }))
    const ratingCells = screen.getAllByTestId('rating-stars')
    expect(ratingCells[0]).toHaveAttribute('data-rating', '1')
  })

  it('sorts by favourite when Fav header is clicked', () => {
    const books = [
      makeBook('1', 'Not Fav', 'A', { tags: [] }),
      makeBook('2', 'Fav', 'B', { tags: ['favourite'] })
    ]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Fav' }))
    const cells = screen.getAllByRole('cell')
    const titles = cells.map((c) => c.textContent).filter((t) => t === 'Not Fav' || t === 'Fav')
    expect(titles[0]).toBe('Not Fav')
  })

  it('sorts by shelf when Shelf & tags header is clicked', () => {
    const books = [
      makeBook('1', 'Z Book', 'A', { status: 'to-read' }),
      makeBook('2', 'A Book', 'B', { status: 'currently-reading' })
    ]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Shelf & tags' }))
    // 'currently-reading' < 'to-read' alphabetically
    const cells = screen.getAllByRole('cell')
    const titles = cells.map((c) => c.textContent).filter((t) => t === 'Z Book' || t === 'A Book')
    expect(titles[0]).toBe('A Book')
  })

  it('opens the shelf/tags editor from the list row without navigating', () => {
    const books = [makeBook('1', 'Dune', 'Frank Herbert', { status: 'to-read', tags: ['sci-fi'] })]
    render(<TableHarness books={books} knownShelves={['owned']} knownTags={['sci-fi']} />)
    const trigger = screen.getByRole('button', { name: /Edit shelf and tags for Dune/ })
    // Trigger shows the current shelf and tags before it's clicked.
    expect(trigger).toHaveTextContent('sci-fi')
    fireEvent.click(trigger)
    expect(screen.getByText('+ Add shelf')).toBeInTheDocument()
  })

  it('falls back to a generic label for the shelf editor when the book is missing', () => {
    const book = create(UserBookSchema, {
      id: '1',
      status: 'to-read',
      tags: [],
      formats: [],
      addedAt: '2024-01-01T00:00:00Z'
    })
    render(<TableHarness books={[book]} knownShelves={[]} knownTags={[]} />)
    expect(screen.getByRole('button', { name: 'Edit shelf and tags for book' })).toBeInTheDocument()
  })

  it('sorts by date added when Date added header is clicked', () => {
    const books = [
      makeBook('1', 'Newer', 'A', { addedAt: '2024-06-01T00:00:00Z' }),
      makeBook('2', 'Older', 'B', { addedAt: '2023-01-01T00:00:00Z' })
    ]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Date added' }))
    const cells = screen.getAllByRole('cell')
    const titles = cells.map((c) => c.textContent).filter((t) => t === 'Newer' || t === 'Older')
    expect(titles[0]).toBe('Older')
  })

  it('sorts by date read when Date read header is clicked', () => {
    const books = [
      makeBook('1', 'Early Read', 'A', { finishedAt: ['2022-01-01T00:00:00Z'] }),
      makeBook('2', 'Late Read', 'B', { finishedAt: ['2025-01-01T00:00:00Z'] })
    ]
    render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Date read' }))
    const cells = screen.getAllByRole('cell')
    const titles = cells
      .map((c) => c.textContent)
      .filter((t) => t === 'Early Read' || t === 'Late Read')
    expect(titles[0]).toBe('Early Read')
  })

  it('cycles sort direction through asc -> desc -> none on triple click', () => {
    render(<TableHarness books={[makeBook('1', 'A')]} knownShelves={[]} knownTags={[]} />)
    const btn = screen.getByRole('button', { name: 'Author' })
    fireEvent.click(btn) // asc
    fireEvent.click(btn) // desc
    fireEvent.click(btn) // null — back to default
    expect(btn.textContent).toBe('Author')
  })

  describe('column visibility', () => {
    it('hides a column when toggled off via Columns popover', () => {
      render(<TableHarness books={[makeBook('1', 'Dune')]} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: 'Columns' }))

      const isbnCheckbox = screen.getByRole('checkbox', { name: 'ISBN' })
      expect(isbnCheckbox).toBeChecked()
      fireEvent.click(isbnCheckbox)

      expect(screen.queryByRole('columnheader', { name: 'ISBN' })).not.toBeInTheDocument()
    })

    it('shows a hidden column when toggled on', () => {
      localStorage.setItem(
        'backlog:library:columns',
        JSON.stringify([
          'cover',
          'title',
          'author',
          'pages',
          'rating',
          'favourite',
          'owned',
          'shelf',
          'added',
          'read'
        ])
      )
      render(<TableHarness books={[]} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: 'Columns' }))
      const isbnCheckbox = screen.getByRole('checkbox', { name: 'ISBN' })
      expect(isbnCheckbox).not.toBeChecked()
      fireEvent.click(isbnCheckbox)

      expect(screen.getByRole('columnheader', { name: 'ISBN' })).toBeInTheDocument()
    })

    it('cover and title columns are always visible and not in the toggle list', () => {
      render(<TableHarness books={[]} knownShelves={[]} knownTags={[]} />)
      fireEvent.click(screen.getByRole('button', { name: 'Columns' }))
      // alwaysVisible columns are not in the toggleable list
      expect(screen.queryByRole('checkbox', { name: 'Cover' })).not.toBeInTheDocument()
      expect(screen.queryByRole('checkbox', { name: 'Title' })).not.toBeInTheDocument()
    })

    it('empty-state colSpan matches visible column count', () => {
      // Only the description toggle + cover + title + actions remain.
      localStorage.setItem('backlog:library:columns', JSON.stringify([]))
      render(<TableHarness books={[]} knownShelves={[]} knownTags={[]} />)
      const emptyCell = withinTable().getByText('No books match the current filters.').closest('td')
      expect(emptyCell).toHaveAttribute('colspan', '4')
    })
  })

  describe('description quick peek', () => {
    function withDescription(id: string, title: string, description: string) {
      return makeBook(id, title, 'A', {
        book: create(BookSchema, { title, authors: ['A'], description })
      })
    }

    it('expands and collapses the description in a row below the book', () => {
      render(
        <TableHarness
          books={[withDescription('1', 'Dune', 'A desert planet.')]}
          knownShelves={[]}
          knownTags={[]}
        />
      )
      const table = withinTable()
      expect(table.queryByText('A desert planet.')).not.toBeInTheDocument()

      const toggle = table.getByRole('button', { name: 'Show description of Dune' })
      expect(toggle).toHaveAttribute('aria-expanded', 'false')
      fireEvent.click(toggle)

      const description = table.getByText('A desert planet.')
      const hide = table.getByRole('button', { name: 'Hide description of Dune' })
      expect(hide).toHaveAttribute('aria-expanded', 'true')
      expect(description.closest('td')).toHaveAttribute(
        'colspan',
        String(table.getAllByRole('columnheader').length)
      )

      fireEvent.click(hide)
      expect(table.queryByText('A desert planet.')).not.toBeInTheDocument()
    })

    it('expands each book independently', () => {
      render(
        <TableHarness
          books={[
            withDescription('1', 'Dune', 'Desert.'),
            withDescription('2', 'Emma', 'Regency.')
          ]}
          knownShelves={[]}
          knownTags={[]}
        />
      )
      const table = withinTable()
      fireEvent.click(table.getByRole('button', { name: 'Show description of Dune' }))
      expect(table.getByText('Desert.')).toBeInTheDocument()
      expect(table.queryByText('Regency.')).not.toBeInTheDocument()
    })

    it('has no toggle for a book without a description', () => {
      render(<TableHarness books={[makeBook('1', 'Bare')]} knownShelves={[]} knownTags={[]} />)
      expect(screen.queryByRole('button', { name: /description of Bare/ })).not.toBeInTheDocument()
      expect(screen.queryByRole('button', { name: 'Show description' })).not.toBeInTheDocument()
    })

    it('offers the toggle on the mobile cards', () => {
      render(
        <TableHarness
          books={[withDescription('1', 'Dune', 'Desert.')]}
          knownShelves={[]}
          knownTags={[]}
        />
      )
      expect(screen.getByRole('button', { name: 'Show description' })).toBeInTheDocument()
    })
  })

  describe('ownership / format filters', () => {
    it('filters to books with own-physical tag when Physical is selected', () => {
      const books = [
        makeBook('1', 'Physical Book', 'A', { tags: ['own-physical'] }),
        makeBook('2', 'No Physical', 'B', { tags: [] })
      ]
      render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Physical' }))

      expect(withinTable().getByText('Physical Book')).toBeInTheDocument()
      expect(screen.queryByText('No Physical')).not.toBeInTheDocument()
    })

    it('counts own-bol books as Digital when the Digital filter is selected', () => {
      const books = [
        makeBook('1', 'Bol Book', 'A', { tags: ['own-bol'] }),
        makeBook('2', 'Not Digital', 'B', { tags: ['own-physical'] })
      ]
      render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Digital' }))

      expect(withinTable().getByText('Bol Book')).toBeInTheDocument()
      expect(screen.queryByText('Not Digital')).not.toBeInTheDocument()
    })

    it('filters to books with own-bol tag when Kobo store is selected', () => {
      const books = [
        makeBook('1', 'Bol Book', 'A', { tags: ['own-bol'] }),
        makeBook('2', 'Other', 'B', { tags: ['own-digital'] })
      ]
      render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Kobo store' }))

      expect(withinTable().getByText('Bol Book')).toBeInTheDocument()
      expect(screen.queryByText('Other')).not.toBeInTheDocument()
    })

    it('shows a book that matches any selected ownership filter', () => {
      const books = [
        makeBook('1', 'Physical Book', 'A', { tags: ['own-physical'] }),
        makeBook('2', 'Other', 'B', { tags: [] })
      ]
      render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Physical' }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Kobo store' }))

      expect(withinTable().getByText('Physical Book')).toBeInTheDocument()
      expect(screen.queryByText('Other')).not.toBeInTheDocument()
    })

    it('filters to books with epub format when EPUB is selected', () => {
      const books = [
        makeBook('1', 'Epub Book', 'A', { formats: ['epub'] }),
        makeBook('2', 'PDF Only', 'B', { formats: ['pdf'] })
      ]
      render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'EPUB' }))

      expect(withinTable().getByText('Epub Book')).toBeInTheDocument()
      expect(screen.queryByText('PDF Only')).not.toBeInTheDocument()
    })

    it('shows all books when Clear filters is clicked', () => {
      const books = [
        makeBook('1', 'Physical Book', 'A', { tags: ['own-physical'] }),
        makeBook('2', 'No Physical', 'B', { tags: [] })
      ]
      render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Physical' }))

      expect(screen.queryByText('No Physical')).not.toBeInTheDocument()

      fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }))

      expect(withinTable().getByText('Physical Book')).toBeInTheDocument()
      expect(withinTable().getByText('No Physical')).toBeInTheDocument()
    })

    it('shows active filter count badge on Filters button', () => {
      render(<TableHarness books={[]} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Physical' }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'PDF' }))

      expect(screen.getByText('2')).toBeInTheDocument()
    })

    it('filters to books with kobo-sync tag when Synced to Kobo is selected', () => {
      const books = [
        makeBook('1', 'Kobo Book', 'A', { tags: ['kobo-sync'] }),
        makeBook('2', 'Non-Kobo Book', 'B', { tags: [] })
      ]
      render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Synced to Kobo' }))

      expect(withinTable().getByText('Kobo Book')).toBeInTheDocument()
      expect(screen.queryByText('Non-Kobo Book')).not.toBeInTheDocument()
    })

    it('clears kobo filter when Clear filters is clicked', () => {
      const books = [
        makeBook('1', 'Kobo Book', 'A', { tags: ['kobo-sync'] }),
        makeBook('2', 'Non-Kobo Book', 'B', { tags: [] })
      ]
      render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Synced to Kobo' }))

      expect(screen.queryByText('Non-Kobo Book')).not.toBeInTheDocument()

      fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }))

      expect(withinTable().getByText('Kobo Book')).toBeInTheDocument()
      expect(withinTable().getByText('Non-Kobo Book')).toBeInTheDocument()
    })

    it('applies ownership and format filters together (AND between groups)', () => {
      const books = [
        makeBook('1', 'Both', 'A', { tags: ['own-physical'], formats: ['epub'] }),
        makeBook('2', 'Physical no epub', 'B', { tags: ['own-physical'], formats: ['pdf'] }),
        makeBook('3', 'Epub no physical', 'C', { tags: [], formats: ['epub'] })
      ]
      render(<TableHarness books={books} knownShelves={[]} knownTags={[]} />)

      fireEvent.click(screen.getByRole('button', { name: /Filters/ }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'Physical' }))
      fireEvent.click(screen.getByRole('checkbox', { name: 'EPUB' }))

      expect(withinTable().getByText('Both')).toBeInTheDocument()
      expect(screen.queryByText('Physical no epub')).not.toBeInTheDocument()
      expect(screen.queryByText('Epub no physical')).not.toBeInTheDocument()
    })
  })
})
