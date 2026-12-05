import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { GetSeriesResponseSchema } from '@/lib/gen/books/v1/library_pb'

vi.mock('@/hooks/useBookSeries', () => ({ useBookSeries: vi.fn() }))
const mockAddBook = vi.fn()
const mockMutate = vi.fn()

vi.mock('@/hooks/useBooks', () => ({ useCreateBook: () => mockAddBook }))
vi.mock('swr', () => ({ mutate: (...args: unknown[]) => mockMutate(...args) }))

import SeriesVolumes from '@/components/books/SeriesVolumes'
import { useBookSeries } from '@/hooks/useBookSeries'

function mockSeries(entries: object[] | undefined) {
  // @ts-expect-error -- partial SWRResponse for test purposes
  vi.mocked(useBookSeries).mockReturnValue({
    data: entries && create(GetSeriesResponseSchema, { name: 'Discworld', entries })
  })
}

describe('SeriesVolumes', () => {
  it('lists the other volumes, leaving out the current book', () => {
    mockSeries([
      { position: 1, userBook: { id: 'ub-1', status: 'read', book: { id: 'b1', title: 'Mort' } } },
      {
        position: 2,
        userBook: { id: 'ub-2', status: 'to-read', book: { id: 'b2', title: 'Sourcery' } }
      },
      { position: 3, external: { provider: 'hardcover', title: 'Wyrd Sisters', authors: [] } }
    ])
    render(<SeriesVolumes name="Discworld" bookId="b1" />)
    expect(screen.queryByText('Mort')).not.toBeInTheDocument()
    expect(screen.getByText('Sourcery')).toBeInTheDocument()
    expect(screen.getByText('Wyrd Sisters')).toBeInTheDocument()
  })

  it('renders nothing when the book is alone or the series is loading', () => {
    mockSeries([
      { position: 1, userBook: { id: 'ub-1', status: 'read', book: { id: 'b1', title: 'Mort' } } }
    ])
    const { container, rerender } = render(<SeriesVolumes name="Discworld" bookId="b1" />)
    expect(container).toBeEmptyDOMElement()
    mockSeries(undefined)
    rerender(<SeriesVolumes name="Discworld" bookId="b1" />)
    expect(container).toBeEmptyDOMElement()
  })

  it('refreshes the series and library after adding a missing volume', async () => {
    mockAddBook.mockResolvedValue({})
    mockSeries([
      { position: 3, external: { provider: 'hardcover', title: 'Wyrd Sisters', authors: [] } }
    ])
    render(<SeriesVolumes name="Discworld" bookId="b1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Add to Want to read' }))
    await waitFor(() => expect(mockMutate).toHaveBeenCalledTimes(2))
  })
})
