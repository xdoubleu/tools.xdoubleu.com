import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { Code, ConnectError } from '@connectrpc/connect'

const mockSetStatus = vi.fn()
const mockRemove = vi.fn()
const mockAdd = vi.fn()
const mockPush = vi.fn()

vi.mock('@/hooks/useMovies', () => ({
  useMovieTitle: vi.fn(),
  useMoviesActions: vi.fn(() => ({
    add: mockAdd,
    setStatus: mockSetStatus,
    remove: mockRemove
  }))
}))

let mockSearch = ''
vi.mock('@/hooks/navigation', () => ({
  useRouter: () => ({ push: mockPush }),
  useSearchParams: () => new URLSearchParams(mockSearch)
}))

import MovieTitleClient from '@/components/movies/MovieTitleClient'
import { useMovieTitle } from '@/hooks/useMovies'
import {
  BacklogEntrySchema,
  GetTitleResponseSchema,
  SeasonSchema
} from '@/lib/gen/movies/v1/movies_pb'

type MockTitleValue = { data?: unknown; error?: Error; isLoading?: boolean }

function mockTitle(value: MockTitleValue) {
  // @ts-expect-error -- partial SWRResponse
  vi.mocked(useMovieTitle).mockReturnValue({ isLoading: false, ...value })
}

const spirited = create(GetTitleResponseSchema, {
  overview: 'A girl in a spirit world.',
  entry: create(BacklogEntrySchema, {
    id: 'e-1',
    mediaType: 'movie',
    title: 'Spirited Away',
    originalTitle: '千と千尋の神隠し',
    releaseDate: '2001-07-20',
    genres: ['Animation', 'Fantasy'],
    runtime: 125,
    status: 'watched',
    watchedAt: [new Date(2026, 9, 7, 12).toISOString(), '']
  })
})

beforeEach(() => {
  vi.clearAllMocks()
  mockSearch = ''
})

function openRemove() {
  fireEvent.click(screen.getByRole('button', { name: 'More actions' }))
  fireEvent.click(screen.getByRole('menuitem', { name: 'Remove from backlog' }))
}

describe('MovieTitleClient', () => {
  it('shows the title details and watch dates', () => {
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)

    expect(screen.getByRole('heading', { name: 'Spirited Away' })).toBeInTheDocument()
    expect(screen.getByText('千と千尋の神隠し')).toBeInTheDocument()
    expect(screen.getByText('Movie · 2001 · 125 min')).toBeInTheDocument()
    expect(screen.getByText('Fantasy')).toBeInTheDocument()
    expect(screen.getByText('A girl in a spirit world.')).toBeInTheDocument()
    expect(screen.getByLabelText('Watch 1 date')).toHaveValue('2026-10-07')
    expect(screen.getByLabelText('Watch 2 date')).toHaveValue('')
    expect(screen.getByText('Date unknown')).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Watched' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('region', { name: 'Rating' })).toBeInTheDocument()
  })

  it('shows the season count for series', () => {
    mockTitle({
      data: create(GetTitleResponseSchema, {
        entry: create(BacklogEntrySchema, {
          id: 'e-2',
          mediaType: 'series',
          title: 'Breaking Bad',
          originalTitle: 'Breaking Bad',
          seasonCount: 1,
          status: 'want'
        })
      })
    })
    render(<MovieTitleClient id="e-2" />)
    expect(screen.getByText('Series · 1 season')).toBeInTheDocument()
    expect(screen.queryByText('Watched', { selector: 'p' })).not.toBeInTheDocument()
  })

  it('changes status', async () => {
    mockSetStatus.mockResolvedValue(undefined)
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)

    fireEvent.click(screen.getByRole('tab', { name: 'Dropped' }))
    await waitFor(() => expect(mockSetStatus).toHaveBeenCalledWith('e-1', 'dropped', false))
  })

  it('removes after confirming, then returns to the backlog', async () => {
    mockRemove.mockResolvedValue(undefined)
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)

    openRemove()
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Remove' })))
    expect(mockRemove).toHaveBeenCalledWith('e-1')
    expect(mockPush).toHaveBeenCalledWith('/movies')
  })

  it('shows the poster at card size and marks removal as destructive', () => {
    mockTitle({
      data: create(GetTitleResponseSchema, {
        entry: create(BacklogEntrySchema, {
          id: 'e-1',
          title: 'Spirited Away',
          posterPath: '/p.jpg',
          status: 'want'
        })
      })
    })
    const { container } = render(<MovieTitleClient id="e-1" />)
    expect(container.querySelector('img')?.getAttribute('src')).toContain('w342/p.jpg')
    fireEvent.click(screen.getByRole('button', { name: 'More actions' }))
    expect(screen.getByRole('menuitem', { name: 'Remove from backlog' })).toHaveClass('text-danger')
  })

  it('shows adding progress', async () => {
    mockAdd.mockReturnValue(new Promise(() => {}))
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)
    fireEvent.click(screen.getByRole('button', { name: 'Add to family list' }))
    expect(await screen.findByRole('button', { name: 'Adding…' })).toBeDisabled()
  })

  it('adds the title to the other list, keeping its status', async () => {
    mockAdd.mockResolvedValue(undefined)
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)

    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Add to family list' }))
    )
    expect(mockAdd).toHaveBeenCalledWith(
      expect.objectContaining({ mediaType: 'movie' }),
      'watched',
      true,
      true
    )
    expect(screen.getByRole('button', { name: 'Added to family list' })).toBeDisabled()
  })

  it('offers my list from the family list, and returns to it', () => {
    mockSearch = 'list=shared'
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)

    expect(screen.getByRole('button', { name: 'Add to my list' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Movies & series' })).toHaveAttribute(
      'href',
      '/movies?list=shared'
    )
  })

  it('reports a failed add to the other list', async () => {
    mockAdd.mockRejectedValue(new Error('nope'))
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)

    await act(async () =>
      fireEvent.click(screen.getByRole('button', { name: 'Add to family list' }))
    )
    expect(screen.getByText(/Couldn.t add/)).toBeInTheDocument()
  })

  it('reports a failed status change', async () => {
    mockSetStatus.mockRejectedValue(new Error('nope'))
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)

    await act(async () => fireEvent.click(screen.getByRole('tab', { name: 'Dropped' })))
    expect(screen.getByText(/Couldn.t update status/)).toBeInTheDocument()
  })

  it('reports a failed remove and stays on the page', async () => {
    mockRemove.mockRejectedValue(new Error('nope'))
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)

    openRemove()
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Remove' })))
    expect(screen.getByText(/Couldn.t remove/)).toBeInTheDocument()
    expect(mockPush).not.toHaveBeenCalled()
  })

  it('shows loading and error states', () => {
    mockTitle({ isLoading: true })
    const { rerender } = render(<MovieTitleClient id="e-1" />)
    expect(screen.getByText('Loading title…')).toBeInTheDocument()

    mockTitle({ error: new Error('nope') })
    rerender(<MovieTitleClient id="e-1" />)
    expect(screen.getByText('Failed to load title.')).toBeInTheDocument()
    // Heading plus the breadcrumb's current page.
    expect(screen.getAllByText('Movies & series')).toHaveLength(2)

    mockTitle({})
    rerender(<MovieTitleClient id="e-1" />)
    expect(screen.getByText('Failed to load title.')).toBeInTheDocument()
  })

  it('keeps showing loaded data when revalidation fails', () => {
    mockTitle({ data: spirited, error: new Error('offline') })
    render(<MovieTitleClient id="e-1" />)
    expect(screen.getByRole('heading', { name: 'Spirited Away' })).toBeInTheDocument()
  })

  it('stops showing a title removed elsewhere', () => {
    mockTitle({ data: spirited, error: new ConnectError('gone', Code.NotFound) })
    render(<MovieTitleClient id="e-1" />)
    expect(screen.getByText('Failed to load title.')).toBeInTheDocument()
  })

  it('links back and names the title in the breadcrumb and dialog', () => {
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)
    expect(screen.getByRole('link', { name: 'Movies & series' })).toHaveAttribute('href', '/movies')
    expect(screen.getAllByText('Spirited Away')).toHaveLength(2)

    openRemove()
    expect(screen.getByText('Remove Spirited Away?')).toBeInTheDocument()
    expect(screen.queryByText(/Couldn.t remove/)).not.toBeInTheDocument()
    expect(screen.queryByText(/Couldn.t update status/)).not.toBeInTheDocument()
  })

  it('leaves out what a bare series lacks', () => {
    mockTitle({
      data: create(GetTitleResponseSchema, {
        entry: create(BacklogEntrySchema, {
          id: 'e-3',
          mediaType: 'series',
          title: 'Dark',
          originalTitle: 'Dark',
          seasonCount: 3,
          status: 'want'
        })
      })
    })
    const { container } = render(<MovieTitleClient id="e-3" />)
    expect(screen.getByText('Series · 3 seasons')).toBeInTheDocument()
    // Heading and breadcrumb only: an identical original title isn't repeated.
    expect(screen.getAllByText('Dark')).toHaveLength(2)
    // Only the header's action row wraps; an empty genre row would add a second.
    expect(container.querySelectorAll('div.flex-wrap.gap-2')).toHaveLength(1)
    expect(container.querySelector('p.text-sm:empty')).toBeNull()
  })

  it('locks the status while saving and clears an old error on success', async () => {
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)
    const select = () => screen.getByRole('tab', { name: 'Want' })
    expect(select()).toBeEnabled()

    mockSetStatus.mockRejectedValueOnce(new Error('nope'))
    await act(async () => fireEvent.click(select()))
    expect(screen.getByText(/Couldn.t update status/)).toBeInTheDocument()
    expect(select()).toBeEnabled()

    let resolve!: () => void
    mockSetStatus.mockReturnValueOnce(new Promise<void>((res) => (resolve = res)))
    fireEvent.click(select())
    expect(select()).toBeDisabled()
    expect(screen.queryByText(/Couldn.t update status/)).not.toBeInTheDocument()
    await act(async () => resolve())
    expect(select()).toBeEnabled()
  })

  it('shows removing progress and clears an old error on retry', async () => {
    mockTitle({ data: spirited })
    render(<MovieTitleClient id="e-1" />)
    openRemove()

    mockRemove.mockRejectedValueOnce(new Error('nope'))
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Remove' })))
    expect(screen.getByText(/Couldn.t remove/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Remove' })).toBeInTheDocument()

    let resolve!: () => void
    mockRemove.mockReturnValueOnce(new Promise<void>((res) => (resolve = res)))
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))
    expect(screen.getByRole('button', { name: 'Removing…' })).toBeInTheDocument()
    expect(screen.queryByText(/Couldn.t remove/)).not.toBeInTheDocument()
    await act(async () => resolve())
    expect(mockPush).toHaveBeenCalledWith('/movies')
  })
})

describe('MovieTitleClient series', () => {
  it('shows the season checklist instead of movie watches', () => {
    mockTitle({
      data: create(GetTitleResponseSchema, {
        entry: create(BacklogEntrySchema, {
          id: 's-1',
          mediaType: 'series',
          title: 'Dark',
          status: 'watching'
        }),
        seasons: [create(SeasonSchema, { number: 1, name: 'Season 1', aired: true })]
      })
    })
    render(<MovieTitleClient id="s-1" />)
    expect(screen.getByRole('region', { name: 'Seasons' })).toBeInTheDocument()
    expect(screen.getByLabelText('Season 1')).not.toBeChecked()
    expect(screen.queryByRole('region', { name: 'Watched' })).not.toBeInTheDocument()
  })
})
