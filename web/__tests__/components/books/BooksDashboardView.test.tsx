import { render, screen, fireEvent } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import {
  UserBookSchema,
  BookSchema,
  LibraryResponseSchema,
  SeriesState,
  SeriesSummarySchema,
  NextSeriesVolumeSchema
} from '@/lib/gen/books/v1/library_pb'
import type { DashboardChartState } from '@/hooks/useDashboardChartState'

vi.mock('@/components/books/BooksProgressChart', () => ({
  default: () => <div data-testid="books-progress-chart" />
}))

import BooksDashboardView from '@/components/books/BooksDashboardView'

function makeLibrary() {
  return create(LibraryResponseSchema, {
    reading: [
      create(UserBookSchema, {
        id: 'ub-1',
        status: 'currently-reading',
        book: create(BookSchema, { title: 'Reading Book', authors: ['Author A'] })
      })
    ],
    wishlist: [create(UserBookSchema, { id: 'ub-2', status: 'to-read' })],
    finished: [create(UserBookSchema, { id: 'ub-3', status: 'read' })]
  })
}

function makeChart(view: 'ytd' | 'all' = 'ytd'): DashboardChartState<'ytd' | 'all'> {
  return {
    view,
    setView: vi.fn(),
    start: '2025-01-01',
    setStart: vi.fn(),
    end: '2026-01-01',
    setEnd: vi.fn()
  }
}

function renderView(overrides: Partial<Parameters<typeof BooksDashboardView>[0]> = {}) {
  return render(
    <BooksDashboardView
      library={makeLibrary()}
      chart={makeChart()}
      allTimeChartData={[]}
      renderReadingCard={(ub) => <span>card-{ub.id}</span>}
      actions={null}
      {...overrides}
    />
  )
}

describe('BooksDashboardView', () => {
  it('renders stat cards derived from the library', () => {
    renderView()
    expect(screen.getByText('Total books')).toBeInTheDocument()
    expect(screen.getByText('Read this year')).toBeInTheDocument()
  })

  const mortLibrary = () =>
    create(LibraryResponseSchema, {
      finished: [
        create(UserBookSchema, {
          id: 'ub-9',
          status: 'read',
          book: create(BookSchema, { title: 'Mort', seriesName: 'Discworld', seriesTotal: 4 })
        })
      ]
    })

  const listed = (
    name: string,
    state: SeriesState,
    next?: { position: number; title: string; owned: boolean }
  ) =>
    create(SeriesSummarySchema, {
      name,
      state,
      total: 4,
      next: next && create(NextSeriesVolumeSchema, next)
    })

  it('shows in-progress series only when there are some', () => {
    const { unmount } = renderView()
    expect(screen.queryByText('Series')).not.toBeInTheDocument()
    unmount()
    renderView({ library: mortLibrary(), seriesStates: [] })
    expect(screen.queryByText('Series')).not.toBeInTheDocument()
  })

  it('shows progress and an owned next volume', () => {
    renderView({
      library: mortLibrary(),
      seriesStates: [
        listed('Discworld', SeriesState.IN_PROGRESS, {
          position: 2,
          title: 'Sourcery',
          owned: true
        })
      ]
    })
    expect(screen.getByText('Series')).toBeInTheDocument()
    expect(screen.getByText('1 of 4 read')).toBeInTheDocument()
    expect(screen.getByText('Next: #2 Sourcery')).toBeInTheDocument()
    expect(screen.queryByText(/not in library/)).not.toBeInTheDocument()
    const bar = screen.getByRole('progressbar', { name: 'Discworld progress' })
    expect(bar).toHaveAttribute('aria-valuenow', '25')
  })

  it('marks a next volume only Hardcover has as not in library', () => {
    renderView({
      library: mortLibrary(),
      seriesStates: [
        listed('Discworld', SeriesState.IN_PROGRESS, {
          position: 2,
          title: 'Sourcery',
          owned: false
        })
      ]
    })
    expect(screen.getByText('Next: #2 Sourcery · not in library')).toBeInTheDocument()
  })

  it('hides dropped, finished and wanted series', () => {
    renderView({
      library: mortLibrary(),
      seriesStates: [
        listed('Discworld', SeriesState.DROPPED),
        listed('Done', SeriesState.FINISHED),
        listed('Later', SeriesState.WANTED),
        listed('Line', SeriesState.NOT_A_SERIES)
      ]
    })
    expect(screen.queryByText('Series')).not.toBeInTheDocument()
    expect(screen.queryByText('Discworld')).not.toBeInTheDocument()
  })

  it('renders the supplied reading card', () => {
    renderView()
    expect(screen.getByText('card-ub-1')).toBeInTheDocument()
  })

  it('requests a view change when the All time tab is clicked', () => {
    const chart = makeChart('ytd')
    renderView({ chart })
    expect(screen.queryByLabelText('From')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('tab', { name: 'All time' }))
    expect(chart.setView).toHaveBeenCalledWith('all')
  })

  it('shows the all-time chart and date inputs in the all view', () => {
    renderView({ chart: makeChart('all'), allTimeChartData: [{ label: 'Jan', value: 1 }] })
    expect(screen.getByTestId('books-progress-chart')).toBeInTheDocument()
    expect(screen.getByLabelText('From')).toBeInTheDocument()
    expect(screen.getByLabelText('To')).toBeInTheDocument()
  })
})
