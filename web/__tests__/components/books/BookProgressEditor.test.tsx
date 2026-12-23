import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { UserBookSchema, BookSchema } from '@/lib/gen/books/v1/library_pb'

const mockUpdateProgress = vi.fn()
const mockMutate = vi.fn()

vi.mock('swr', async () => ({
  ...(await vi.importActual('swr')),
  mutate: (...args: unknown[]) => mockMutate(...args)
}))

vi.mock('@/hooks/usePhysicalCopy', () => ({
  usePhysicalCopy: () => ({ data: undefined }),
  useUpdatePhysicalCopy: () => vi.fn()
}))

vi.mock('@/hooks/useReadingState', () => ({
  useReadingState: () => ({ data: undefined })
}))

vi.mock('@/hooks/useBooks', () => ({
  useUpdateProgress: () => mockUpdateProgress
}))

vi.mock('@/components/books/BookProgressBar', () => {
  return {
    default: function MockProgressBar() {
      return <div role="progressbar" data-testid="progress-bar" />
    }
  }
})

const mockTrack = vi.fn()
vi.mock('@/lib/analytics', () => ({
  track: (...args: unknown[]) => mockTrack(...args)
}))

import BookProgressEditor from '@/components/books/BookProgressEditor'

type MakeBookOverrides = {
  progressMode?: string
  currentPage?: number
  progressPercent?: number
  tags?: string[]
  pageCount?: number
}

function makeBook(overrides: MakeBookOverrides = {}) {
  return create(UserBookSchema, {
    id: 'ub-1',
    bookId: 'book-1',
    status: 'currently-reading',
    progressMode: overrides.progressMode ?? 'pages',
    currentPage: overrides.currentPage ?? 50,
    progressPercent: overrides.progressPercent ?? 0,
    tags: overrides.tags ?? [],
    formats: [],
    book: create(BookSchema, {
      title: 'Test Book',
      authors: ['Author'],
      pageCount: overrides.pageCount ?? 200
    })
  })
}

describe('BookProgressEditor', () => {
  beforeEach(() => {
    mockUpdateProgress.mockReset()
    mockMutate.mockReset()
    mockUpdateProgress.mockResolvedValue({})
  })

  it('shows a visible Update progress button', () => {
    render(<BookProgressEditor userBook={makeBook()} />)
    expect(screen.getByRole('button', { name: 'Update progress for Test Book' })).toHaveTextContent(
      'Update progress'
    )
  })

  it('falls back to a generic label when the book has no title', () => {
    const book = makeBook()
    book.book = undefined
    render(<BookProgressEditor userBook={book} />)
    expect(screen.getByRole('button', { name: 'Update progress' })).toBeInTheDocument()
  })

  it('renders extra actions next to the button', () => {
    render(
      <BookProgressEditor userBook={makeBook()} actions={<button>Mark as completed</button>} />
    )
    expect(screen.getByRole('button', { name: 'Mark as completed' })).toBeInTheDocument()
  })

  it('renders the progress bar in read-only mode initially', () => {
    render(<BookProgressEditor userBook={makeBook()} />)
    expect(screen.getByTestId('progress-bar')).toBeInTheDocument()
    expect(screen.queryByLabelText('Current page')).not.toBeInTheDocument()
  })

  it('has no quick-step button', () => {
    render(<BookProgressEditor userBook={makeBook()} />)
    expect(screen.queryByLabelText('Advance one page')).not.toBeInTheDocument()
    expect(screen.queryByText('+1')).not.toBeInTheDocument()
  })

  it('opens the progress dialog when Update progress is clicked', () => {
    render(<BookProgressEditor userBook={makeBook()} />)
    fireEvent.click(screen.getByRole('button', { name: /Update progress/ }))
    expect(screen.getByLabelText('Current page')).toBeInTheDocument()
  })

  it('commits pages progress on Enter and calls UpdateProgress', async () => {
    render(<BookProgressEditor userBook={makeBook({ progressMode: 'pages', currentPage: 50 })} />)
    fireEvent.click(screen.getByRole('button', { name: /Update progress/ }))

    const input = screen.getByLabelText('Current page')
    fireEvent.change(input, { target: { value: '120' } })
    fireEvent.keyDown(input, { key: 'Enter' })

    await waitFor(() => {
      expect(mockUpdateProgress).toHaveBeenCalledWith({
        bookId: 'book-1',
        progressMode: 'pages',
        currentPage: 120,
        progressPercent: 0,
        readAt: expect.any(String)
      })
    })
    expect(mockMutate).toHaveBeenCalledWith('/books')
  })

  it('commits percent progress when the Save button is clicked', async () => {
    render(
      <BookProgressEditor
        userBook={makeBook({ progressMode: 'percent', progressPercent: 20, tags: ['own-digital'] })}
      />
    )
    fireEvent.click(screen.getByRole('button', { name: /Update progress/ }))

    const input = screen.getByLabelText('Progress percent')
    fireEvent.change(input, { target: { value: '75' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() => {
      expect(mockUpdateProgress).toHaveBeenCalledWith(
        expect.objectContaining({ progressPercent: 75 })
      )
    })
  })

  it('closes editor after successful save', async () => {
    render(<BookProgressEditor userBook={makeBook()} />)
    fireEvent.click(screen.getByRole('button', { name: /Update progress/ }))
    expect(screen.getByLabelText('Current page')).toBeInTheDocument()

    fireEvent.keyDown(screen.getByLabelText('Current page'), { key: 'Enter' })

    await waitFor(() => {
      expect(screen.queryByLabelText('Current page')).not.toBeInTheDocument()
    })
  })

  it('pressing Escape cancels editing without saving', () => {
    render(<BookProgressEditor userBook={makeBook({ currentPage: 50 })} />)
    fireEvent.click(screen.getByRole('button', { name: /Update progress/ }))

    const input = screen.getByLabelText('Current page')
    fireEvent.change(input, { target: { value: '99' } })
    fireEvent.keyDown(input, { key: 'Escape' })

    expect(screen.queryByLabelText('Current page')).not.toBeInTheDocument()
    expect(mockUpdateProgress).not.toHaveBeenCalled()
  })

  it('calls onSaved after successful save', async () => {
    const onSaved = vi.fn()
    render(<BookProgressEditor userBook={makeBook()} onSaved={onSaved} />)
    fireEvent.click(screen.getByRole('button', { name: /Update progress/ }))
    fireEvent.keyDown(screen.getByLabelText('Current page'), { key: 'Enter' })

    await waitFor(() => {
      expect(onSaved).toHaveBeenCalled()
    })
  })

  it('selects the existing value on focus so retyping does not require clearing it first', () => {
    render(<BookProgressEditor userBook={makeBook({ currentPage: 50 })} />)
    fireEvent.click(screen.getByRole('button', { name: /Update progress/ }))

    const input = screen.getByLabelText('Current page') as HTMLInputElement
    const selectSpy = vi.spyOn(input, 'select')
    fireEvent.focus(input)

    expect(selectSpy).toHaveBeenCalled()
  })

  it('tracks the dialog opening with its source', () => {
    render(<BookProgressEditor userBook={makeBook()} />)
    fireEvent.click(screen.getByRole('button', { name: /Update progress/ }))
    expect(mockTrack).toHaveBeenCalledWith('book_progress_dialog_opened', {
      source: 'progress_editor'
    })
  })
})
