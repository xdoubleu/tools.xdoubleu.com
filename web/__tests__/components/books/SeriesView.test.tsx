import { render, screen, fireEvent, waitFor, within } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import {
  BookSchema,
  LibraryResponseSchema,
  SeriesState,
  SeriesSummarySchema,
  UserBookSchema
} from '@/lib/gen/books/v1/library_pb'

const drop = vi.fn()
const undoDrop = vi.fn()
vi.mock('@/hooks/useSeriesList', () => ({
  useSeriesActions: () => ({ add: vi.fn(), drop, undoDrop })
}))

import SeriesView, { seriesCovers } from '@/components/books/SeriesView'

type Volume = { id: string; title: string; seriesName: string; seriesPosition: number }

function owned(volume: Volume, status = 'read') {
  return create(UserBookSchema, {
    id: volume.id,
    status,
    book: create(BookSchema, { ...volume, authors: ['A'] })
  })
}

const library = create(LibraryResponseSchema, {
  finished: [
    owned({ id: '1', title: 'Mort', seriesName: 'Discworld', seriesPosition: 4 }),
    owned({ id: '2', title: 'Eric', seriesName: 'Discworld', seriesPosition: 9 })
  ],
  reading: [
    owned(
      { id: '3', title: 'Guards', seriesName: 'Discworld', seriesPosition: 8 },
      'currently-reading'
    )
  ]
})

const listed = [
  create(SeriesSummarySchema, {
    name: 'Discworld',
    state: SeriesState.IN_PROGRESS,
    total: 41,
    next: { position: 5, title: 'Sourcery' }
  }),
  create(SeriesSummarySchema, { name: 'Wish', state: SeriesState.WANTED, total: 3 }),
  create(SeriesSummarySchema, { name: 'Done', state: SeriesState.FINISHED, total: 2 }),
  create(SeriesSummarySchema, { name: 'Old', state: SeriesState.DROPPED, total: 4 })
]

describe('SeriesView', () => {
  beforeEach(() => {
    drop.mockReset().mockResolvedValue(undefined)
    undoDrop.mockReset().mockResolvedValue(undefined)
  })

  it('groups In progress, Wanted, Finished and collapses Dropped', () => {
    render(<SeriesView library={library} listed={listed} />)
    const headings = screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)
    expect(headings).toEqual(['In progress', 'Wanted', 'Finished'])
    expect(screen.queryByText('Old')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Dropped \(1\)/ }))
    expect(screen.getByText('Old')).toBeInTheDocument()
  })

  it('shows progress, the next volume and links to the series page', () => {
    render(<SeriesView library={library} listed={listed} />)
    const link = screen.getByRole('link', { name: /Discworld/ })
    expect(link).toHaveAttribute('href', '/books/series/Discworld')
    expect(link).toHaveTextContent('2 of 41')
    expect(link).toHaveTextContent('Next: #5 Sourcery')
  })

  it('drops a series and restores a dropped one', async () => {
    render(<SeriesView library={library} listed={listed} />)
    const wanted = screen.getByRole('region', { name: 'Wanted' })
    fireEvent.click(within(wanted).getByRole('button', { name: 'Drop' }))
    await waitFor(() => expect(drop).toHaveBeenCalledWith('Wish'))

    fireEvent.click(screen.getByRole('button', { name: /Dropped \(1\)/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Undo drop' }))
    await waitFor(() => expect(undoDrop).toHaveBeenCalledWith('Old'))
  })

  it('has no drop action on a finished series', () => {
    render(<SeriesView library={library} listed={listed} />)
    const finished = screen.getByRole('region', { name: 'Finished' })
    expect(within(finished).queryByRole('button')).not.toBeInTheDocument()
  })

  it('says so while the list is loading', () => {
    render(<SeriesView library={library} listed={undefined} />)
    expect(screen.getByText('No series yet.')).toBeInTheDocument()
  })

  it('says so when there are no series', () => {
    render(<SeriesView library={library} listed={[]} />)
    expect(screen.getByText('No series yet.')).toBeInTheDocument()
  })

  it('takes covers from the owned volumes in position order', () => {
    expect(seriesCovers(library, 'Discworld').map((b) => b.title)).toEqual([
      'Mort',
      'Guards',
      'Eric'
    ])
    expect(seriesCovers(library, 'Nothing')).toEqual([])
  })
})
