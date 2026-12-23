import { fireEvent, render, screen, waitFor } from '@testing-library/react'

const verdict = (over: Record<string, unknown>) => ({
  domain: 'books',
  app: 'books',
  itemId: '1',
  verdict: 'up_next',
  reason: 'Fits your sci-fi streak',
  dismissed: false,
  ...over
})

type PersonalData = { verdicts: unknown[] }

type Personal = { data?: PersonalData; error?: Error }

let personal: Personal = {}
const keep = vi.fn()
vi.mock('@/hooks/useTasteBacklog', () => ({
  useBacklogVerdicts: (shared: boolean) =>
    shared
      ? {
          data: {
            verdicts: [
              verdict({ app: 'movies', domain: 'movies', itemId: '9', reason: 'Family pick' })
            ]
          }
        }
      : personal,
  useKeepBacklogItem: () => keep
}))
vi.mock('@/components/AppSections', () => ({ __esModule: true, default: () => null }))

type LinkProps = { href: string; children: React.ReactNode }
vi.mock('@/components/ui/link', () => ({
  Link: ({ href, children }: LinkProps) => <a href={href}>{children}</a>
}))

import TasteBacklogClient from '@/components/taste/TasteBacklogClient'

beforeEach(() => {
  keep.mockReset().mockResolvedValue(undefined)
  personal = {
    data: {
      verdicts: [
        verdict({}),
        verdict({ itemId: '2', verdict: 'consider_dropping', reason: 'Stale for a year' }),
        verdict({ itemId: '3', verdict: 'consider_dropping', dismissed: true, reason: 'Kept' }),
        verdict({ app: 'games', domain: 'games', itemId: '5', reason: 'Short game' })
      ]
    }
  }
})

describe('TasteBacklogClient', () => {
  it('lists up next and consider dropping per app, with the shared movies apart', () => {
    render(<TasteBacklogClient />)
    expect(screen.getByText('Fits your sci-fi streak')).toBeInTheDocument()
    expect(screen.getByText('Stale for a year')).toBeInTheDocument()
    expect(screen.queryByText('Kept')).not.toBeInTheDocument()
    expect(screen.getByText('Family pick')).toBeInTheDocument()
    expect(screen.getByText('Short game')).toBeInTheDocument()
    const links = screen.getAllByRole('link', { name: 'Open' }).map((a) => a.getAttribute('href'))
    expect(links).toContain('/books/2')
    expect(links).toContain('/movies/9?list=shared')
  })

  it('keeps an item', async () => {
    render(<TasteBacklogClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Keep' }))
    await waitFor(() => expect(keep).toHaveBeenCalledWith('books', '2'))
  })

  it('shows an error when a keep fails', async () => {
    keep.mockRejectedValue(new Error('x'))
    render(<TasteBacklogClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Keep' }))
    expect(await screen.findByRole('alert')).toHaveTextContent("Couldn't keep")
  })

  it('shows loading and error states', () => {
    personal = {}
    const { rerender } = render(<TasteBacklogClient />)
    expect(screen.getByRole('status')).toBeInTheDocument()
    personal = { error: new Error('x') }
    rerender(<TasteBacklogClient />)
    expect(screen.getByRole('alert')).toBeInTheDocument()
  })
})
