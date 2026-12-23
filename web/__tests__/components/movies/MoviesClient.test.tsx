let mockListParam = ''
const mockReplace = vi.fn()
const mockPush = vi.fn()
vi.mock('@/hooks/navigation', () => ({
  useRouter: () => ({ push: mockPush, replace: mockReplace }),
  usePathname: () => '/movies',
  useSearchParams: () => new URLSearchParams(mockListParam)
}))

import { act, fireEvent, render, screen } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { Code, ConnectError } from '@connectrpc/connect'

const mockAdd = vi.fn()
const mockFetchPage = vi.fn()

vi.mock('@/hooks/useMovies', () => ({
  useMoviesBacklog: vi.fn(),
  useFetchMoviesBacklogPage: vi.fn(() => mockFetchPage),
  useMovieSearch: vi.fn(),
  useMoviesActions: vi.fn(() => ({
    add: mockAdd,
    remove: vi.fn()
  }))
}))

import MoviesClient from '@/components/movies/MoviesClient'
import { useMovieSearch, useMoviesBacklog } from '@/hooks/useMovies'
import {
  BacklogEntrySchema,
  ListBacklogResponseSchema,
  SearchResultSchema,
  SearchTitlesResponseSchema
} from '@/lib/gen/movies/v1/movies_pb'

const matrix = create(BacklogEntrySchema, {
  id: 'e-1',
  mediaType: 'movie',
  tmdbId: 603n,
  title: 'The Matrix',
  releaseDate: '1999-03-30',
  posterPath: '/matrix.jpg',
  status: 'want'
})
const avatar = create(BacklogEntrySchema, {
  id: 'e-2',
  mediaType: 'movie',
  tmdbId: 999n,
  title: 'Avatar 5',
  releaseDate: '2099-12-18',
  status: 'want'
})

type MockBacklogValue = { data?: unknown; error?: Error; isLoading?: boolean }

function mockBacklog(value: MockBacklogValue) {
  // @ts-expect-error -- partial SWRResponse
  vi.mocked(useMoviesBacklog).mockReturnValue({ isLoading: false, ...value })
}

function mockSearch(value: MockBacklogValue) {
  // @ts-expect-error -- partial SWRResponse
  vi.mocked(useMovieSearch).mockReturnValue({ isLoading: false, ...value })
}

function openAdd() {
  if (!screen.queryByLabelText('Search TMDB')) {
    fireEvent.click(screen.getAllByRole('button', { name: 'Add a title' })[0])
  }
}

function search(text: string) {
  openAdd()
  fireEvent.change(screen.getByLabelText('Search TMDB'), { target: { value: text } })
  act(() => {
    vi.advanceTimersByTime(300)
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  mockSearch({})
})

describe('MoviesClient backlog', () => {
  it('opens the stats section from the section tabs', () => {
    mockBacklog({ data: create(ListBacklogResponseSchema, { entries: [], hasMore: false }) })
    mockPush.mockClear()
    render(<MoviesClient />)
    expect(screen.getByRole('tab', { name: 'Backlog' })).toHaveAttribute('aria-selected', 'true')
    fireEvent.click(screen.getByRole('tab', { name: 'Stats' }))
    expect(mockPush).toHaveBeenCalledWith('/movies/stats')
  })

  it('lists entries with poster, type and release info', () => {
    mockBacklog({
      data: create(ListBacklogResponseSchema, { entries: [matrix, avatar], hasMore: false })
    })
    render(<MoviesClient />)

    expect(screen.getByRole('link', { name: /The Matrix/ })).toHaveAttribute('href', '/movies/e-1')
    expect(screen.getByText(/1999/)).toBeInTheDocument()
    expect(screen.getByText(/Releases 2099-12-18/)).toBeInTheDocument()
    expect(screen.getByRole('presentation')).toHaveAttribute(
      'src',
      'https://image.tmdb.org/t/p/w92/matrix.jpg'
    )
    expect(
      screen.getByText(/not endorsed, certified, or otherwise approved by TMDB/)
    ).toBeInTheDocument()
  })

  it('falls back to an initial when the poster fails to load', () => {
    mockBacklog({ data: create(ListBacklogResponseSchema, { entries: [matrix] }) })
    render(<MoviesClient />)
    fireEvent.error(screen.getByRole('presentation'))
    expect(screen.queryByRole('presentation')).not.toBeInTheDocument()
    expect(screen.getByText('T')).toBeInTheDocument()
  })

  it('shows each status as a badge', () => {
    mockBacklog({ data: create(ListBacklogResponseSchema, { entries: [matrix] }) })
    render(<MoviesClient />)
    expect(screen.getByRole('link', { name: /The Matrix/ })).toHaveTextContent('Want')
  })

  it('refetches with the chosen filters', () => {
    mockBacklog({ data: create(ListBacklogResponseSchema, { entries: [matrix] }) })
    render(<MoviesClient />)

    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'watched' } })
    fireEvent.change(screen.getByLabelText('Type'), { target: { value: 'series' } })
    fireEvent.change(screen.getByLabelText('Sort'), { target: { value: 'title' } })

    expect(vi.mocked(useMoviesBacklog)).toHaveBeenLastCalledWith({
      status: 'watched',
      mediaType: 'series',
      sort: 'title',
      onMyServices: false
    })
    expect(screen.getByRole('status')).toHaveTextContent('1 result')
  })

  it('offers every filter option, starting from all titles by recency', () => {
    mockBacklog({ data: create(ListBacklogResponseSchema, { entries: [matrix] }) })
    render(<MoviesClient />)
    const options = (label: string) =>
      Array.from((screen.getByLabelText(label) as HTMLSelectElement).options).map((o) => [
        o.value,
        o.textContent
      ])

    expect(options('Type')).toEqual([
      ['', 'All types'],
      ['movie', 'Movies'],
      ['series', 'Series']
    ])
    expect(options('Status')[0]).toEqual(['', 'All statuses'])
    expect(options('Sort')).toEqual([
      ['added', 'Recently added'],
      ['title', 'Title'],
      ['release', 'Release date'],
      ['rating', 'Rating']
    ])
    expect(screen.getByLabelText('Sort')).toHaveValue('added')
  })

  it('filters to titles on my services, and marks them', () => {
    const streaming = create(BacklogEntrySchema, { ...matrix, onMyServices: true })
    mockBacklog({ data: create(ListBacklogResponseSchema, { entries: [avatar] }) })
    const { rerender } = render(<MoviesClient />)
    expect(screen.getAllByText('On my services')).toHaveLength(1) // the chip alone

    mockBacklog({ data: create(ListBacklogResponseSchema, { entries: [streaming] }) })
    rerender(<MoviesClient />)
    expect(screen.getAllByText('On my services')).toHaveLength(2) // chip and row badge
    const chip = screen.getByRole('button', { name: 'On my services' })
    expect(chip).toHaveAttribute('aria-pressed', 'false')

    fireEvent.click(chip)

    expect(chip).toHaveAttribute('aria-pressed', 'true')
    expect(vi.mocked(useMoviesBacklog)).toHaveBeenLastCalledWith(
      expect.objectContaining({ onMyServices: true })
    )
  })

  it('links to the settings', () => {
    mockBacklog({ data: create(ListBacklogResponseSchema, { entries: [] }) })
    render(<MoviesClient />)

    expect(screen.getByRole('link', { name: /Settings/ })).toHaveAttribute(
      'href',
      '/movies/settings'
    )
  })

  it('loads more pages', async () => {
    mockFetchPage.mockResolvedValue({ items: [avatar], hasMore: false })
    mockBacklog({ data: create(ListBacklogResponseSchema, { entries: [matrix], hasMore: true }) })
    render(<MoviesClient />)

    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Load more' })))
    expect(mockFetchPage).toHaveBeenCalledWith(1)
    expect(screen.getByText('Avatar 5')).toBeInTheDocument()
  })

  it('shows loading and error states', () => {
    mockBacklog({ isLoading: true })
    const { rerender } = render(<MoviesClient />)
    expect(screen.getByText('Loading backlog…')).toBeInTheDocument()

    mockBacklog({ error: new Error('boom') })
    rerender(<MoviesClient />)
    expect(screen.getByText('Failed to load backlog.')).toBeInTheDocument()
  })
})

describe('MoviesClient search', () => {
  const results = create(SearchTitlesResponseSchema, {
    results: [
      create(SearchResultSchema, {
        mediaType: 'series',
        tmdbId: 1396n,
        title: 'Breaking Bad',
        releaseDate: '2008-01-20'
      }),
      create(SearchResultSchema, {
        mediaType: 'movie',
        tmdbId: 603n,
        title: 'The Matrix',
        status: 'watched'
      })
    ]
  })

  beforeEach(() => {
    mockBacklog({})
    vi.useFakeTimers()
  })
  afterEach(() => vi.useRealTimers())

  it('keeps the TMDB search out of the page until adding a title', () => {
    render(<MoviesClient />)
    expect(screen.queryByLabelText('Search TMDB')).not.toBeInTheDocument()
    openAdd()
    expect(screen.getByRole('dialog', { name: 'Add a title' })).toBeInTheDocument()
    expect(screen.getByLabelText('Search TMDB')).toHaveValue('')
  })

  it('waits for typing to pause before searching', () => {
    render(<MoviesClient />)
    openAdd()
    fireEvent.change(screen.getByLabelText('Search TMDB'), { target: { value: 'br' } })
    act(() => {
      vi.advanceTimersByTime(299)
    })
    expect(vi.mocked(useMovieSearch)).not.toHaveBeenCalled()
    act(() => {
      vi.advanceTimersByTime(1)
    })
    expect(vi.mocked(useMovieSearch)).toHaveBeenCalledWith('br')
  })

  it('ignores one-character queries, padding included', () => {
    render(<MoviesClient />)
    search('  b  ')
    expect(vi.mocked(useMovieSearch)).not.toHaveBeenCalled()
  })

  it('restarts the wait on every keystroke', () => {
    render(<MoviesClient />)
    openAdd()
    const input = screen.getByLabelText('Search TMDB')
    fireEvent.change(input, { target: { value: 'ab' } })
    act(() => {
      vi.advanceTimersByTime(200)
    })
    fireEvent.change(input, { target: { value: 'abc' } })
    act(() => {
      vi.advanceTimersByTime(200)
    })
    expect(vi.mocked(useMovieSearch)).not.toHaveBeenCalled()
    act(() => {
      vi.advanceTimersByTime(100)
    })
    expect(vi.mocked(useMovieSearch).mock.calls.map(([q]) => q)).toEqual(['abc'])
  })

  it('shows results with quick actions or the existing status', () => {
    mockSearch({ data: results })
    render(<MoviesClient />)
    search('br')

    expect(screen.getByText('Breaking Bad')).toBeInTheDocument()
    expect(screen.getByText('2008')).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Want' })).toHaveLength(1)
    expect(screen.getByText('Watched', { selector: 'span' })).toBeInTheDocument()
  })

  it('adds a series as wanted in one tap', async () => {
    mockAdd.mockResolvedValue({})
    mockSearch({ data: results })
    render(<MoviesClient />)
    search('br')

    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Want' })))
    expect(mockAdd).toHaveBeenCalledWith(
      expect.objectContaining({ mediaType: 'series', tmdbId: 1396n }),
      'want',
      false
    )
  })

  it.each([
    ['Today', false],
    ['A while ago', true]
  ])('asks when a watched series was seen: %s', async (choice, unknownDate) => {
    mockAdd.mockResolvedValue({})
    mockSearch({ data: results })
    render(<MoviesClient />)
    search('br')

    fireEvent.click(screen.getByRole('button', { name: 'Watched' }))
    expect(mockAdd).not.toHaveBeenCalled()
    expect(screen.getByText('When did you watch Breaking Bad?')).toBeInTheDocument()
    await act(async () => fireEvent.click(screen.getByRole('button', { name: choice })))
    expect(mockAdd).toHaveBeenCalledWith(
      expect.objectContaining({ mediaType: 'series', tmdbId: 1396n }),
      'watched',
      unknownDate
    )
    expect(screen.queryByText('When did you watch Breaking Bad?')).not.toBeInTheDocument()
  })

  it('reports a failed add', async () => {
    mockAdd.mockRejectedValue(new Error('nope'))
    mockSearch({ data: results })
    render(<MoviesClient />)
    search('br')

    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Want' })))
    expect(screen.getByText(/Couldn.t add/)).toBeInTheDocument()
  })

  it('shows loading, empty and error states', () => {
    mockSearch({ isLoading: true })
    const { rerender } = render(<MoviesClient />)
    search('zz')
    expect(screen.getByText('Loading results…')).toBeInTheDocument()

    mockSearch({ data: create(SearchTitlesResponseSchema, { results: [] }) })
    rerender(<MoviesClient />)
    expect(screen.getByText(/No movies or series match/)).toBeInTheDocument()

    mockSearch({ error: new ConnectError('off', Code.FailedPrecondition) })
    rerender(<MoviesClient />)
    expect(screen.getByText(/TMDB is not configured/)).toBeInTheDocument()

    mockSearch({ error: new Error('boom') })
    rerender(<MoviesClient />)
    expect(screen.getByText('Search failed. Try again.')).toBeInTheDocument()
  })
})

describe('MoviesClient lists', () => {
  beforeEach(() => {
    mockListParam = ''
    mockReplace.mockClear()
  })

  it('switches to the family list through the URL', () => {
    render(<MoviesClient />)
    expect(screen.getByRole('tab', { name: 'Mine' })).toHaveAttribute('aria-selected', 'true')
    fireEvent.click(screen.getByRole('tab', { name: 'Family' }))
    expect(mockReplace).toHaveBeenCalledWith('/movies?list=shared')
  })

  it('keeps the family list on its links and switches back', () => {
    mockListParam = 'list=shared'
    render(<MoviesClient />)
    expect(screen.getByRole('tab', { name: 'Family' })).toHaveAttribute('aria-selected', 'true')
    fireEvent.click(screen.getByRole('tab', { name: 'Stats' }))
    expect(mockPush).toHaveBeenCalledWith('/movies/stats?list=shared')
    fireEvent.click(screen.getByRole('tab', { name: 'Mine' }))
    expect(mockReplace).toHaveBeenCalledWith('/movies')
  })
})
