import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { SeriesState, SeriesSummarySchema } from '@/lib/gen/books/v1/library_pb'

const mockAdd = vi.fn()
const mockDrop = vi.fn()
const mockUndo = vi.fn()
const mockNotSeries = vi.fn()
vi.mock('@/hooks/useSeriesList', () => ({
  useSeriesList: vi.fn(),
  useSeriesActions: () => ({
    add: mockAdd,
    drop: mockDrop,
    undoDrop: mockUndo,
    setNotASeries: mockNotSeries
  })
}))

import SeriesActions, { AddSeriesButton } from '@/components/books/SeriesActions'
import { useSeriesList } from '@/hooks/useSeriesList'

type ListedSeries = { name: string; state: SeriesState }

function listing(...series: ListedSeries[]) {
  // @ts-expect-error -- partial SWRResponse for test purposes
  vi.mocked(useSeriesList).mockReturnValue({
    data: series.map((s) => create(SeriesSummarySchema, s))
  })
}

describe('SeriesActions', () => {
  beforeEach(() => {
    mockAdd.mockReset().mockResolvedValue(undefined)
    mockDrop.mockReset().mockResolvedValue(undefined)
    mockUndo.mockReset().mockResolvedValue(undefined)
    mockNotSeries.mockReset().mockResolvedValue(undefined)
  })

  it('renders nothing until the list loads', () => {
    // @ts-expect-error -- partial SWRResponse for test purposes
    vi.mocked(useSeriesList).mockReturnValue({ data: undefined })
    const { container } = render(<SeriesActions name="X" />)
    expect(container).toBeEmptyDOMElement()
  })

  it('adds an untracked series', async () => {
    listing()
    render(<SeriesActions name="X" />)
    expect(screen.queryByRole('button', { name: 'Drop series' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Add series' }))
    expect(screen.getByRole('button', { name: 'Adding…' })).toBeDisabled()
    await waitFor(() => expect(mockAdd).toHaveBeenCalledWith('X'))
  })

  it('drops a wanted series and shows its state', async () => {
    listing({ name: 'X', state: SeriesState.WANTED })
    render(<SeriesActions name="X" />)
    expect(screen.getByText('Wanted')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Add series' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Drop series' }))
    expect(screen.getByRole('button', { name: 'Dropping…' })).toBeDisabled()
    await waitFor(() => expect(mockDrop).toHaveBeenCalledWith('X'))
  })

  it('undoes a drop', async () => {
    listing({ name: 'X', state: SeriesState.DROPPED })
    render(<SeriesActions name="X" />)
    expect(screen.getByText('Dropped')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Drop series' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(screen.getByRole('button', { name: 'Restoring…' })).toBeDisabled()
    await waitFor(() => expect(mockUndo).toHaveBeenCalledWith('X'))
  })

  it('marks a series as not a reading series', async () => {
    listing({ name: 'X', state: SeriesState.WANTED })
    render(<SeriesActions name="X" />)
    fireEvent.click(screen.getByRole('button', { name: 'Not a reading series' }))
    await waitFor(() => expect(mockNotSeries).toHaveBeenCalledWith('X', true))
  })

  it('shows the note and undoes a not-a-series mark', async () => {
    listing({ name: 'X', state: SeriesState.NOT_A_SERIES })
    render(<SeriesActions name="X" />)
    expect(screen.getByText('Not treated as a series')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Drop series' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Add series' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(screen.getByRole('button', { name: 'Restoring…' })).toBeDisabled()
    await waitFor(() => expect(mockNotSeries).toHaveBeenCalledWith('X', false))
  })

  it('reports a failed not-a-series undo', async () => {
    listing({ name: 'X', state: SeriesState.NOT_A_SERIES })
    mockNotSeries.mockRejectedValueOnce(new Error('nope'))
    render(<SeriesActions name="X" />)
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Try again')
  })

  it('reports a failed action and recovers on retry', async () => {
    listing({ name: 'X', state: SeriesState.IN_PROGRESS })
    mockDrop.mockRejectedValueOnce(new Error('nope'))
    render(<SeriesActions name="X" />)
    fireEvent.click(screen.getByRole('button', { name: 'Drop series' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Try again')
    fireEvent.click(screen.getByRole('button', { name: 'Drop series' }))
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
  })
})

describe('AddSeriesButton', () => {
  beforeEach(() => mockAdd.mockReset().mockResolvedValue(undefined))

  it('adds the series', async () => {
    listing()
    render(<AddSeriesButton name="X" />)
    fireEvent.click(screen.getByRole('button', { name: 'Add series' }))
    await waitFor(() => expect(mockAdd).toHaveBeenCalledWith('X'))
  })

  it('shows a failure', async () => {
    listing()
    mockAdd.mockRejectedValueOnce(new Error('nope'))
    render(<AddSeriesButton name="X" />)
    fireEvent.click(screen.getByRole('button', { name: 'Add series' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Failed to add')
  })

  it('hides for a tracked series, a missing name or an unloaded list', () => {
    listing({ name: 'X', state: SeriesState.WANTED })
    const { container, rerender } = render(<AddSeriesButton name="X" />)
    expect(container).toBeEmptyDOMElement()
    rerender(<AddSeriesButton name="" />)
    expect(container).toBeEmptyDOMElement()
    // @ts-expect-error -- partial SWRResponse for test purposes
    vi.mocked(useSeriesList).mockReturnValue({ data: undefined })
    rerender(<AddSeriesButton name="Y" />)
    expect(container).toBeEmptyDOMElement()
  })
})
