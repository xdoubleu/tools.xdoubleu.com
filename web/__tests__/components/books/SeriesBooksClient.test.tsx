import { render, screen, fireEvent, waitFor, within } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { GetSeriesResponseSchema } from '@/lib/gen/books/v1/library_pb'

const mockAddBook = vi.fn()
const mockMutate = vi.fn()

vi.mock('@/hooks/useBookSeries', () => ({ useBookSeries: vi.fn() }))

type SeriesActionsProps = { name: string }
vi.mock('@/components/books/SeriesActions', () => ({
  default: ({ name }: SeriesActionsProps) => <div data-testid="series-actions">{name}</div>
}))
vi.mock('@/hooks/useBooks', () => ({ useCreateBook: () => mockAddBook }))
vi.mock('swr', () => ({ mutate: (...args: unknown[]) => mockMutate(...args) }))

import SeriesBooksClient from '@/components/books/SeriesBooksClient'
import { useBookSeries } from '@/hooks/useBookSeries'

const mockUseBookSeries = vi.mocked(useBookSeries)

function series(overrides = {}) {
  return create(GetSeriesResponseSchema, {
    name: 'Discworld',
    total: 41,
    entries: [
      {
        position: 1,
        userBook: { id: 'ub-1', status: 'read', book: { title: 'The Colour of Magic' } }
      },
      {
        position: 2,
        external: {
          provider: 'hardcover',
          providerId: '9780552131063',
          title: 'The Light Fantastic',
          authors: ['Terry Pratchett', 'Co Author'],
          seriesName: 'Discworld',
          seriesPosition: 2,
          seriesTotal: 41
        }
      },
      { userBook: { id: 'ub-3', status: 'to-read', book: { title: 'Unordered' } } }
    ],
    ...overrides
  })
}

function mockState(state: Partial<ReturnType<typeof useBookSeries>>) {
  // @ts-expect-error -- partial SWRResponse for test purposes
  mockUseBookSeries.mockReturnValue({
    data: undefined,
    error: undefined,
    isLoading: false,
    ...state
  })
}

describe('SeriesBooksClient', () => {
  beforeEach(() => {
    mockAddBook.mockReset()
    mockMutate.mockReset()
  })

  it('lists owned and missing volumes in order', () => {
    mockState({ data: series() })
    render(<SeriesBooksClient name="Discworld" />)

    expect(mockUseBookSeries).toHaveBeenCalledWith('Discworld')
    expect(screen.getByRole('link', { name: 'Books' })).toHaveAttribute('href', '/books/library')
    expect(screen.getByRole('link', { name: 'Library' })).toHaveAttribute('href', '/books/library')
    expect(within(screen.getByRole('navigation')).getByText('Discworld')).toBeInTheDocument()
    expect(screen.queryByText('No books in this series yet.')).toBeNull()
    expect(screen.getByText('1 of 41 read · 2 in your library · 1 missing')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'The Colour of Magic' })).toHaveAttribute(
      'href',
      '/books/ub-1'
    )
    expect(screen.getByText('#1').tagName).toBe('SPAN')
    expect(screen.getByText('#2').tagName).toBe('SPAN')
    expect(screen.getByText('Read')).toHaveClass('text-success')
    expect(screen.getByText('Want to read')).toHaveClass('text-subtle')
    expect(screen.getByTestId('series-missing')).toHaveTextContent('The Light Fantastic')
    expect(screen.getByText('Terry Pratchett, Co Author')).toBeInTheDocument()
    expect(screen.queryByText('Failed to add. Try again.')).toBeNull()
    const unordered = screen.getByRole('link', { name: 'Unordered' })
    // Only the title paragraph: no position line.
    expect(unordered.querySelectorAll('p')).toHaveLength(1)
  })

  it('shows a volume an owned omnibus covers as included, not missing', () => {
    mockState({
      data: create(GetSeriesResponseSchema, {
        name: 'Discworld',
        total: 2,
        entries: [
          {
            position: 1,
            userBook: {
              id: 'ub-1',
              status: 'read',
              book: { title: 'Omnibus', seriesPosition: 1, seriesPositionEnd: 2 }
            }
          },
          {
            position: 2,
            external: { title: 'Book Two' },
            coveredBy: { id: 'ub-1', status: 'read', book: { title: 'Omnibus' } }
          }
        ]
      })
    })
    render(<SeriesBooksClient name="Discworld" />)

    expect(screen.queryByTestId('series-missing')).toBeNull()
    const covered = screen.getByTestId('series-covered')
    expect(covered).toHaveTextContent('Book Two')
    expect(covered).toHaveTextContent('In Omnibus')
    expect(screen.getByRole('link', { name: /Book Two/ })).toHaveAttribute('href', '/books/ub-1')
    expect(screen.getByText('2 of 2 read · 2 in your library')).toBeInTheDocument()
  })

  it('labels a covered volume of an unread omnibus', () => {
    mockState({
      data: create(GetSeriesResponseSchema, {
        name: 'Discworld',
        total: 2,
        entries: [
          {
            external: { title: 'Book Two' },
            coveredBy: { id: 'ub-1', status: 'to-read', book: { title: 'Omnibus' } }
          }
        ]
      })
    })
    render(<SeriesBooksClient name="Discworld" />)

    expect(screen.getByTestId('series-covered')).toHaveTextContent('In omnibus')
    expect(screen.queryByText('Read in omnibus')).toBeNull()
  })

  it('opens the external page from a missing volume without the add button navigating', async () => {
    mockAddBook.mockResolvedValue({})
    mockState({ data: series() })
    render(<SeriesBooksClient name="Discworld" />)

    const link = screen.getByRole('link', { name: /The Light Fantastic/ })
    expect(link).toHaveAttribute('href', '/books/external/hardcover/9780552131063')
    const add = screen.getByRole('button', { name: 'Add to Want to read' })
    expect(link).not.toContainElement(add)
    fireEvent.click(add)
    await waitFor(() => expect(mockAddBook).toHaveBeenCalled())
  })

  it('does not link a missing volume without a provider id', () => {
    mockState({
      data: series({ entries: [{ external: { provider: 'hardcover', title: 'Bare' } }] })
    })
    render(<SeriesBooksClient name="Discworld" />)
    expect(screen.queryByRole('link', { name: /Bare/ })).toBeNull()
    expect(screen.getByRole('button', { name: 'Add to Want to read' })).toBeInTheDocument()
  })

  it('adds a missing volume to the to-read shelf with its series', async () => {
    mockAddBook.mockResolvedValue({})
    mockState({ data: series() })
    render(<SeriesBooksClient name="Discworld" />)

    fireEvent.click(screen.getByRole('button', { name: 'Add to Want to read' }))
    await waitFor(() =>
      expect(mockAddBook).toHaveBeenCalledWith(
        expect.objectContaining({
          title: 'The Light Fantastic',
          author: 'Terry Pratchett, Co Author',
          status: 'to-read',
          seriesName: 'Discworld',
          seriesPosition: 2,
          seriesTotal: 41
        })
      )
    )
    await waitFor(() => expect(mockMutate).toHaveBeenCalledWith(['/books/series', 'Discworld']))
    expect(mockMutate).toHaveBeenCalledWith('/books')
  })

  it('shows a pending add, then a failure that a retry clears', async () => {
    let reject: (e: Error) => void = () => {}
    mockAddBook.mockReturnValueOnce(new Promise((_, r) => (reject = r)))
    mockState({ data: series() })
    render(<SeriesBooksClient name="Discworld" />)

    fireEvent.click(screen.getByRole('button', { name: 'Add to Want to read' }))
    expect(screen.getByRole('button', { name: 'Adding…' })).toBeDisabled()
    reject(new Error('nope'))
    expect(await screen.findByRole('alert')).toHaveTextContent('Failed to add. Try again.')
    expect(screen.getByRole('button', { name: 'Add to Want to read' })).toBeEnabled()

    mockAddBook.mockResolvedValueOnce({})
    fireEvent.click(screen.getByRole('button', { name: 'Add to Want to read' }))
    await waitFor(() => expect(screen.queryByText('Failed to add. Try again.')).toBeNull())
  })

  it('omits the position and authors lines when a missing volume has none', () => {
    mockState({
      data: series({ entries: [{ external: { provider: 'hardcover', title: 'Bare' } }] })
    })
    render(<SeriesBooksClient name="Discworld" />)
    // Only the title paragraph remains.
    expect(screen.getByTestId('series-missing').querySelectorAll('p')).toHaveLength(1)
  })

  it('says when Hardcover was unavailable', () => {
    mockState({ data: series({ externalUnavailable: true }) })
    render(<SeriesBooksClient name="Discworld" />)
    expect(screen.getByText(/Couldn.t check Hardcover/)).toBeInTheDocument()
  })

  it('renders loading, error and empty states', () => {
    mockState({ isLoading: true })
    const { rerender } = render(<SeriesBooksClient name="Discworld" />)
    expect(screen.getByText('Loading series…')).toBeInTheDocument()
    expect(screen.queryByText('No books in this series yet.')).toBeNull()

    mockState({ error: new Error('x') })
    rerender(<SeriesBooksClient name="Discworld" />)
    expect(screen.getByText('Failed to load series.')).toBeInTheDocument()

    mockState({ data: series({ entries: [] }) })
    rerender(<SeriesBooksClient name="Discworld" />)
    expect(screen.getByText('No books in this series yet.')).toBeInTheDocument()
    expect(screen.queryByTestId('series-entries')).toBeNull()
  })

  it('skips entries with neither side set', () => {
    mockState({ data: series({ entries: [{ position: 1 }] }) })
    render(<SeriesBooksClient name="Discworld" />)
    screen
      .getByRole('list')
      .querySelectorAll('li')
      .forEach((li) => expect(li).toBeEmptyDOMElement())
    expect(screen.queryByTestId('series-missing')).toBeNull()
  })
})
