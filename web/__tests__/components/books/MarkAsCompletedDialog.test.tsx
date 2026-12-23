import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { UserBookSchema, BookSchema } from '@/lib/gen/books/v1/library_pb'

const mockUpdateBookStatus = vi.fn()
const mockMutate = vi.fn()

vi.mock('swr', async () => ({
  ...(await vi.importActual('swr')),
  mutate: (...args: unknown[]) => mockMutate(...args)
}))

vi.mock('@/hooks/useBooks', () => ({
  useUpdateBookStatus: () => mockUpdateBookStatus
}))

import MarkAsCompletedDialog from '@/components/books/MarkAsCompletedDialog'

type MakeBookOverrides = { rating?: number; tags?: string[] }

function makeBook(overrides: MakeBookOverrides = {}) {
  return create(UserBookSchema, {
    id: 'ub-1',
    bookId: 'book-1',
    status: 'currently-reading',
    rating: overrides.rating ?? 0,
    tags: overrides.tags ?? [],
    book: create(BookSchema, { title: 'A Book' })
  })
}

describe('MarkAsCompletedDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockUpdateBookStatus.mockResolvedValue({})
  })

  it('marks the book as read with no rating or favourite by default', async () => {
    render(<MarkAsCompletedDialog userBook={makeBook()} open={true} onOpenChange={vi.fn()} />)

    fireEvent.click(screen.getByRole('button', { name: 'Mark as completed' }))

    await waitFor(() =>
      expect(mockUpdateBookStatus).toHaveBeenCalledWith({
        bookId: 'book-1',
        status: 'read',
        favourite: false,
        rating: '0'
      })
    )
    expect(mockMutate).toHaveBeenCalled()
  })

  it('includes a chosen rating and favourite toggle in the completion call', async () => {
    const onOpenChange = vi.fn()
    const onCompleted = vi.fn()
    render(
      <MarkAsCompletedDialog
        userBook={makeBook()}
        open={true}
        onOpenChange={onOpenChange}
        onCompleted={onCompleted}
      />
    )

    fireEvent.click(screen.getByLabelText('Rate 4 stars'))
    fireEvent.click(screen.getByLabelText('Add to favourites'))
    fireEvent.click(screen.getByRole('button', { name: 'Mark as completed' }))

    await waitFor(() =>
      expect(mockUpdateBookStatus).toHaveBeenCalledWith({
        bookId: 'book-1',
        status: 'read',
        favourite: true,
        rating: '4'
      })
    )
    expect(onOpenChange).toHaveBeenCalledWith(false)
    expect(onCompleted).toHaveBeenCalled()
  })

  it('shows an error and keeps the dialog open when the save fails', async () => {
    mockUpdateBookStatus.mockRejectedValue(new Error('nope'))
    const onOpenChange = vi.fn()
    render(<MarkAsCompletedDialog userBook={makeBook()} open={true} onOpenChange={onOpenChange} />)

    fireEvent.click(screen.getByRole('button', { name: 'Mark as completed' }))

    expect(await screen.findByTestId('mark-completed-error')).toBeInTheDocument()
    expect(onOpenChange).not.toHaveBeenCalledWith(false)
  })

  it('highlights hovered stars and clears the highlight on mouse leave', () => {
    render(<MarkAsCompletedDialog userBook={makeBook()} open={true} onOpenChange={vi.fn()} />)

    const star3 = screen.getByLabelText('Rate 3 stars')
    fireEvent.mouseEnter(star3)
    expect(star3).toHaveClass('text-star')

    fireEvent.mouseLeave(star3.parentElement!)
    expect(star3).toHaveClass('text-border')
  })

  it('resets the chosen rating and favourite when cancelled', () => {
    const onOpenChange = vi.fn()
    render(<MarkAsCompletedDialog userBook={makeBook()} open={true} onOpenChange={onOpenChange} />)

    fireEvent.click(screen.getByLabelText('Rate 4 stars'))
    fireEvent.click(screen.getByLabelText('Add to favourites'))
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    expect(onOpenChange).toHaveBeenCalledWith(false)
    expect(screen.getByLabelText('No rating')).toBeInTheDocument()
    expect(screen.getByLabelText('Add to favourites')).toBeInTheDocument()
  })
})
