import { create } from '@bufbuild/protobuf'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import {
  ExternalBookResultSchema,
  GetExternalBookResponseSchema
} from '@/lib/gen/books/v1/library_pb'

const mockAddBook = vi.fn().mockResolvedValue(undefined)

type AddSeriesButtonProps = { name: string }

vi.mock('@/components/books/SeriesActions', () => ({
  AddSeriesButton: ({ name }: AddSeriesButtonProps) => <button>Add series {name}</button>
}))
vi.mock('@/hooks/useBooks', () => ({
  useExternalBook: vi.fn(),
  useCreateBook: () => mockAddBook,
  useLibrary: () => ({ data: undefined })
}))

const mockRouterPush = vi.fn()
vi.mock('@/hooks/navigation', () => ({
  useRouter: () => ({ push: mockRouterPush })
}))

vi.mock('swr', () => ({ mutate: vi.fn() }))

import ExternalBookDetailClient from '@/app/books/external/[provider]/[providerId]/ExternalBookDetailClient'
import { useExternalBook } from '@/hooks/useBooks'

const mockBook = create(ExternalBookResultSchema, {
  provider: 'hardcover',
  providerId: '9780134190440',
  title: 'The Go Programming Language',
  authors: ['Alan Donovan', 'Brian Kernighan'],
  isbn13: '9780134190440',
  coverUrl: '',
  description: 'A great book about Go.'
})

function mockResult(book = mockBook) {
  // @ts-expect-error -- mock returns partial SWRResponse for test purposes
  vi.mocked(useExternalBook).mockReturnValue({
    data: create(GetExternalBookResponseSchema, { result: book }),
    error: undefined,
    isLoading: false
  })
}

describe('ExternalBookDetailClient', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('offers adding the whole series only for a series book', () => {
    mockResult(create(ExternalBookResultSchema, { ...mockBook, seriesName: 'Go' }))
    const { unmount } = render(
      <ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />
    )
    expect(screen.getByRole('button', { name: 'Add series Go' })).toBeInTheDocument()
    unmount()
    mockResult()
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    expect(screen.queryByRole('button', { name: /Add series/ })).toBeNull()
  })

  it('shows loading state', () => {
    // @ts-expect-error -- partial mock
    vi.mocked(useExternalBook).mockReturnValue({
      data: undefined,
      error: undefined,
      isLoading: true
    })
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    expect(screen.getByText('Loading book…')).toBeInTheDocument()
  })

  it('shows error state', () => {
    // @ts-expect-error -- partial mock
    vi.mocked(useExternalBook).mockReturnValue({
      data: undefined,
      error: new Error('fail'),
      isLoading: false
    })
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    expect(screen.getByText('Failed to load book.')).toBeInTheDocument()
  })

  it('shows not found when there is no result', () => {
    // @ts-expect-error -- partial mock
    vi.mocked(useExternalBook).mockReturnValue({
      data: create(GetExternalBookResponseSchema, {}),
      error: undefined,
      isLoading: false
    })
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    expect(screen.getByText('Book not found.')).toBeInTheDocument()
  })

  it('renders title, authors, isbn and description', () => {
    mockResult()
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    expect(screen.getByRole('heading', { name: 'The Go Programming Language' })).toBeInTheDocument()
    expect(screen.getByText('Alan Donovan, Brian Kernighan')).toBeInTheDocument()
    expect(screen.getByText('ISBN: 9780134190440')).toBeInTheDocument()
    expect(screen.getByText('A great book about Go.')).toBeInTheDocument()
    expect(screen.getByText('Hardcover')).toBeInTheDocument()
  })

  it('omits the author line when the book has no authors', () => {
    mockResult(create(ExternalBookResultSchema, { ...mockBook, authors: [] }))
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    expect(screen.getByRole('heading', { name: 'The Go Programming Language' })).toBeInTheDocument()
    expect(screen.queryByText('Alan Donovan, Brian Kernighan')).not.toBeInTheDocument()
  })

  it('shows no description fallback when description is empty', () => {
    mockResult(create(ExternalBookResultSchema, { ...mockBook, description: '' }))
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    expect(screen.getByText('No description available.')).toBeInTheDocument()
  })

  it('renders breadcrumb with Books and Library links', () => {
    mockResult()
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    expect(screen.getByText('Books').closest('a')).toHaveAttribute('href', '/books/library')
    expect(screen.getByText('Library').closest('a')).toHaveAttribute('href', '/books/library')
  })

  it('opens the add-to-library dialog when "Add to library" is clicked', () => {
    mockResult()
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    fireEvent.click(screen.getByRole('button', { name: 'Add to library' }))
    expect(screen.getByRole('button', { name: 'Add Book' })).toBeInTheDocument()
  })

  it('redirects to the library after the book is added', async () => {
    mockResult()
    render(<ExternalBookDetailClient provider="hardcover" providerId="9780134190440" />)
    fireEvent.click(screen.getByRole('button', { name: 'Add to library' }))
    fireEvent.click(screen.getByRole('button', { name: 'Add Book' }))
    await waitFor(() => {
      expect(mockRouterPush).toHaveBeenCalledWith('/books/library')
    })
  })
})
