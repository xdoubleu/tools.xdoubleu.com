import { render, screen, fireEvent } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import {
  BookSchema,
  LibraryResponseSchema,
  NextSeriesVolumeSchema,
  SeriesState,
  SeriesSummarySchema
} from '@/lib/gen/books/v1/library_pb'

vi.mock('@/hooks/useSeriesList', () => ({ useSeriesList: vi.fn() }))

import SeriesNudge from '@/components/books/SeriesNudge'
import { useSeriesList } from '@/hooks/useSeriesList'

const listed = (state: SeriesState) => ({
  data: [
    create(SeriesSummarySchema, {
      name: 'Discworld',
      state,
      next: create(NextSeriesVolumeSchema, { position: 4, title: 'Mort' })
    })
  ]
})
function mockList(state: SeriesState) {
  // @ts-expect-error -- partial SWRResponse for test purposes
  vi.mocked(useSeriesList).mockReturnValue(listed(state))
}
const library = create(LibraryResponseSchema, {})
const other = create(BookSchema, { title: 'Dune' })

describe('SeriesNudge', () => {
  beforeEach(() => localStorage.clear())

  it('shows the series and its next volume for an unrelated book, and dismisses', () => {
    mockList(SeriesState.IN_PROGRESS)
    render(<SeriesNudge library={library} book={other} />)
    expect(screen.getByRole('link', { name: 'Discworld' })).toBeInTheDocument()
    expect(screen.getByText(/next up: #4 Mort/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByText(/midway/)).not.toBeInTheDocument()
  })

  it('stays hidden once dismissed on this device', () => {
    localStorage.setItem('seriesNudgeDismissed:Discworld', '1')
    mockList(SeriesState.IN_PROGRESS)
    render(<SeriesNudge library={library} book={other} />)
    expect(screen.queryByText(/midway/)).not.toBeInTheDocument()
  })

  it('does not show for the next volume itself', () => {
    mockList(SeriesState.IN_PROGRESS)
    const next = create(BookSchema, { title: 'Mort', seriesName: 'Discworld', seriesPosition: 4 })
    render(<SeriesNudge library={library} book={next} />)
    expect(screen.queryByText(/midway/)).not.toBeInTheDocument()
  })

  it('does not show for a dropped series', () => {
    mockList(SeriesState.DROPPED)
    render(<SeriesNudge library={library} book={other} />)
    expect(screen.queryByText(/midway/)).not.toBeInTheDocument()
  })

  it('does not show for a not-a-series line', () => {
    mockList(SeriesState.NOT_A_SERIES)
    render(<SeriesNudge library={library} book={other} />)
    expect(screen.queryByText(/midway/)).not.toBeInTheDocument()
  })
})
