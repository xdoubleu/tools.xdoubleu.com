import { render, screen, fireEvent } from '@testing-library/react'
import SourceStats from '@/components/books/SourceStats'

type MockStatsSource = {
  source: string
  foundCount: number
  uniqueCount: number
  missedCount: number
}

type MockStatsOverlap = { sources: string[]; count: number }

type MockStatsSeriesComparison = {
  agree: number
  disagree: number
  hardcoverOnly: number
  wikidataOnly: number
  unchecked: number
}

type MockStatsResponse = {
  sources: MockStatsSource[]
  totalBooks: number
  notFoundAnywhere: number
  neverScanned: number
  overlaps: MockStatsOverlap[]
  missedOverlaps: MockStatsOverlap[]
  seriesComparison?: MockStatsSeriesComparison
}

type MockStatsData = {
  data: MockStatsResponse | undefined
  isLoading: boolean
  error: Error | undefined
}

const mockStatsData: MockStatsData = {
  data: undefined,
  isLoading: false,
  error: undefined
}

type MockExactSourcesBook = {
  id: string
  title: string
  authors: string[]
  coverUrl: string
}

type MockExactSourcesResponse = { books: MockExactSourcesBook[] }

type MockExactSourcesData = {
  data: MockExactSourcesResponse | undefined
  isLoading: boolean
  error: Error | undefined
}

const mockExactSourcesData: MockExactSourcesData = {
  data: undefined,
  isLoading: false,
  error: undefined
}

vi.mock('@/hooks/useBooks', () => ({
  useSourceStats: () => mockStatsData,
  useBooksInExactSources: () => mockExactSourcesData
}))

beforeEach(() => {
  mockStatsData.data = undefined
  mockStatsData.isLoading = false
  mockStatsData.error = undefined
  mockExactSourcesData.data = undefined
  mockExactSourcesData.isLoading = false
  mockExactSourcesData.error = undefined
})

describe('SourceStats', () => {
  it('shows a loading state', () => {
    mockStatsData.isLoading = true
    render(<SourceStats />)
    expect(screen.getByText(/loading/i)).toBeInTheDocument()
  })

  it('shows an error state', () => {
    mockStatsData.error = new Error('boom')
    render(<SourceStats />)
    expect(screen.getByText(/failed to load source stats/i)).toBeInTheDocument()
  })

  it('renders one row per source with found/missed/unique counts and the totals', () => {
    mockStatsData.data = {
      sources: [
        { source: 'hardcover', foundCount: 30, uniqueCount: 2, missedCount: 20 },
        { source: 'unicat', foundCount: 5, uniqueCount: 1, missedCount: 45 }
      ],
      totalBooks: 50,
      notFoundAnywhere: 4,
      neverScanned: 3,
      overlaps: [],
      missedOverlaps: []
    }
    render(<SourceStats />)

    expect(screen.getByText('Hardcover')).toBeInTheDocument()
    expect(screen.getByText('UniCat')).toBeInTheDocument()
    expect(screen.getByText('30')).toBeInTheDocument()
    expect(screen.getByText('20')).toBeInTheDocument()
    expect(screen.getByText('2')).toBeInTheDocument()
    expect(screen.getByText('43 found across all sources (in at least one).')).toBeInTheDocument()
    expect(screen.getByText('50 books in the catalog.')).toBeInTheDocument()
    expect(screen.getByText('4 missing from all sources.')).toBeInTheDocument()
    expect(screen.getByText('3 never scanned.')).toBeInTheDocument()
  })

  it('opens a dialog listing the unique books when a Unique count is clicked', () => {
    mockStatsData.data = {
      sources: [{ source: 'unicat', foundCount: 5, uniqueCount: 1, missedCount: 44 }],
      totalBooks: 50,
      notFoundAnywhere: 4,
      neverScanned: 3,
      overlaps: [],
      missedOverlaps: []
    }
    mockExactSourcesData.data = {
      books: [{ id: 'b1', title: 'De Kleine Bibliotheek', authors: ['Iemand'], coverUrl: '' }]
    }
    render(<SourceStats />)

    fireEvent.click(screen.getByText('1'))

    expect(screen.getByText('Unique to UniCat')).toBeInTheDocument()
    expect(screen.getByText('De Kleine Bibliotheek')).toBeInTheDocument()
    expect(screen.getByText('Iemand')).toBeInTheDocument()
  })

  it('does not render a click target when a source has zero unique books', () => {
    mockStatsData.data = {
      sources: [{ source: 'unicat', foundCount: 5, uniqueCount: 0, missedCount: 45 }],
      totalBooks: 50,
      notFoundAnywhere: 4,
      neverScanned: 3,
      overlaps: [],
      missedOverlaps: []
    }
    render(<SourceStats />)

    expect(screen.queryByRole('button', { name: '0' })).not.toBeInTheDocument()
  })

  // With two sources the only overlap spans all, labelled "All sources".
  it('renders an overlap section and opens a dialog for the combo', () => {
    mockStatsData.data = {
      sources: [
        { source: 'unicat', foundCount: 5, uniqueCount: 1, missedCount: 45 },
        { source: 'hardcover', foundCount: 18, uniqueCount: 3, missedCount: 25 }
      ],
      totalBooks: 50,
      notFoundAnywhere: 4,
      neverScanned: 3,
      overlaps: [{ sources: ['unicat', 'hardcover'], count: 12 }],
      missedOverlaps: []
    }
    mockExactSourcesData.data = {
      books: [{ id: 'b2', title: 'Overlap Book', authors: [], coverUrl: '' }]
    }
    render(<SourceStats />)

    expect(screen.getByText('Overlap — found in exactly these sources')).toBeInTheDocument()
    expect(screen.getByText('All sources')).toBeInTheDocument()

    fireEvent.click(screen.getByText('12'))

    expect(screen.getByText('Found in All sources')).toBeInTheDocument()
    expect(screen.getByText('Overlap Book')).toBeInTheDocument()
  })

  it('does not render the overlap section when the combo is zero', () => {
    mockStatsData.data = {
      sources: [{ source: 'hardcover', foundCount: 5, uniqueCount: 5, missedCount: 0 }],
      totalBooks: 5,
      notFoundAnywhere: 0,
      neverScanned: 0,
      overlaps: [{ sources: ['unicat', 'hardcover'], count: 0 }],
      missedOverlaps: []
    }
    render(<SourceStats />)

    expect(screen.queryByText('Overlap — found in exactly these sources')).not.toBeInTheDocument()
  })

  it('renders a missed-overlaps section when the combo is nonzero', () => {
    mockStatsData.data = {
      sources: [{ source: 'hardcover', foundCount: 5, uniqueCount: 5, missedCount: 0 }],
      totalBooks: 5,
      notFoundAnywhere: 0,
      neverScanned: 0,
      overlaps: [],
      missedOverlaps: [{ sources: ['unicat', 'hardcover'], count: 3 }]
    }
    render(<SourceStats />)

    expect(
      screen.getByText('Missed overlaps — missed by exactly these sources')
    ).toBeInTheDocument()
    expect(screen.getByText('All sources')).toBeInTheDocument()
    expect(screen.getByText('3')).toBeInTheDocument()
  })

  it('does not render the missed-overlaps section when the combo is zero', () => {
    mockStatsData.data = {
      sources: [{ source: 'hardcover', foundCount: 5, uniqueCount: 5, missedCount: 0 }],
      totalBooks: 5,
      notFoundAnywhere: 0,
      neverScanned: 0,
      overlaps: [],
      missedOverlaps: [{ sources: ['unicat', 'hardcover'], count: 0 }]
    }
    render(<SourceStats />)

    expect(
      screen.queryByText('Missed overlaps — missed by exactly these sources')
    ).not.toBeInTheDocument()
  })

  it('shows the Wikidata series comparison counts', () => {
    mockStatsData.data = {
      sources: [],
      totalBooks: 0,
      notFoundAnywhere: 0,
      neverScanned: 0,
      overlaps: [],
      missedOverlaps: [],
      seriesComparison: { agree: 4, disagree: 3, hardcoverOnly: 2, wikidataOnly: 1, unchecked: 7 }
    }
    render(<SourceStats />)
    expect(screen.getByText('Agree').nextSibling).toHaveTextContent('4')
    expect(screen.getByText('Disagree').nextSibling).toHaveTextContent('3')
    expect(screen.getByText('Hardcover only').nextSibling).toHaveTextContent('2')
    expect(screen.getByText('Wikidata only').nextSibling).toHaveTextContent('1')
    expect(screen.getByText(/not yet checked/i).nextSibling).toHaveTextContent('7')
  })
})
