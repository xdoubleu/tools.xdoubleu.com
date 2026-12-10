import { render, screen } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { SeriesState, SeriesSummarySchema } from '@/lib/gen/books/v1/library_pb'

vi.mock('@/hooks/useSeriesList', () => ({ useSeriesList: vi.fn() }))

import SeriesBacklog from '@/components/books/SeriesBacklog'
import { useSeriesList } from '@/hooks/useSeriesList'

function listing(data: ReturnType<typeof create<typeof SeriesSummarySchema>>[] | undefined) {
  // @ts-expect-error -- partial SWRResponse for test purposes
  vi.mocked(useSeriesList).mockReturnValue({ data })
}

describe('SeriesBacklog', () => {
  it('shows each wanted series as one row with its next volume', () => {
    listing([
      create(SeriesSummarySchema, {
        name: 'X',
        state: SeriesState.WANTED,
        total: 5,
        next: { position: 1, title: 'One' }
      }),
      create(SeriesSummarySchema, { name: 'Dropped', state: SeriesState.DROPPED }),
      create(SeriesSummarySchema, { name: 'Going', state: SeriesState.IN_PROGRESS }),
      create(SeriesSummarySchema, { name: 'Line', state: SeriesState.NOT_A_SERIES })
    ])
    render(<SeriesBacklog />)
    expect(screen.getByRole('link', { name: /X/ })).toHaveAttribute('href', '/books/series/X')
    expect(screen.getByText('5 volumes, next #1')).toBeInTheDocument()
    expect(screen.queryByText('Dropped')).toBeNull()
    expect(screen.queryByText('Going')).toBeNull()
    expect(screen.queryByText('Line')).toBeNull()
  })

  it('renders nothing without wanted series', () => {
    listing(undefined)
    const { container } = render(<SeriesBacklog />)
    expect(container).toBeEmptyDOMElement()
  })
})
