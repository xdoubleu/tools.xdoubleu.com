import { Code, ConnectError } from '@connectrpc/connect'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { PocketIdSection } from '@/components/settings/PocketIdSection'
import { usePocketIdLink } from '@/hooks/usePocketId'

const mockBegin = vi.fn()
const mockUnlink = vi.fn()
const mockMutate = vi.fn()
const mockSignOut = vi.fn()
const mockReplace = vi.fn()

vi.mock('@/hooks/navigation', () => ({ useRouter: () => ({ replace: mockReplace }) }))
vi.mock('@/hooks/useAuth', () => ({ useSignOut: () => mockSignOut }))
vi.mock('@/hooks/usePocketId', () => ({
  usePocketIdLink: vi.fn(),
  useBeginPocketIdLink: () => mockBegin,
  useUnlinkPocketId: () => mockUnlink
}))

function link(data: unknown, error?: unknown) {
  // @ts-expect-error -- mock returns partial hook response for test purposes
  vi.mocked(usePocketIdLink).mockReturnValue({ data, error, mutate: mockMutate })
}

beforeEach(() => {
  vi.clearAllMocks()
  link({ linked: false, username: '' })
})
afterEach(() => window.history.replaceState(null, '', '/'))

describe('PocketIdSection', () => {
  it('sends the browser to Pocket ID to link', async () => {
    mockBegin.mockResolvedValue('#pocket-id')
    render(<PocketIdSection />)
    fireEvent.click(screen.getByRole('button', { name: 'Link Pocket ID' }))
    await waitFor(() => expect(window.location.hash).toBe('#pocket-id'))
  })

  it('shows the linked account and unlinks it', async () => {
    link({ linked: true, username: 'someone' })
    render(<PocketIdSection />)
    expect(screen.getByText('someone')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Unlink' }))
    await waitFor(() => expect(mockMutate).toHaveBeenCalled())
    expect(mockUnlink).toHaveBeenCalled()
  })

  it('asks for a fresh sign-in when the last one is too old', async () => {
    mockBegin.mockRejectedValue(new ConnectError('stale', Code.FailedPrecondition))
    render(<PocketIdSection />)
    fireEvent.click(screen.getByRole('button', { name: 'Link Pocket ID' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Sign in again' }))
    await waitFor(() => expect(mockReplace).toHaveBeenCalledWith('/auth/sign-in?next=%2Fsettings'))
    expect(mockSignOut).toHaveBeenCalled()
  })

  it('asks a linked person for their passkey instead', async () => {
    link({ linked: true, username: 'someone' })
    mockUnlink.mockRejectedValue(new ConnectError('stale', Code.FailedPrecondition))
    render(<PocketIdSection />)
    fireEvent.click(screen.getByRole('button', { name: 'Unlink' }))
    expect(await screen.findByRole('link', { name: 'Confirm with passkey' })).toHaveAttribute(
      'href',
      expect.stringContaining('confirm=1&next=%2Fsettings')
    )
    expect(screen.queryByRole('button', { name: 'Sign in again' })).not.toBeInTheDocument()
  })

  it('shows what went wrong', async () => {
    mockBegin.mockRejectedValue(new ConnectError("Pocket ID can't be reached", Code.Unavailable))
    render(<PocketIdSection />)
    fireEvent.click(screen.getByRole('button', { name: 'Link Pocket ID' }))
    expect(await screen.findByText("Pocket ID can't be reached")).toBeInTheDocument()
  })

  it('explains an account that is already linked, and a failed load', () => {
    window.history.replaceState(null, '', '/settings?pocket_id=taken')
    link(undefined, new Error('down'))
    render(<PocketIdSection />)
    expect(screen.getByText(/already linked/)).toBeInTheDocument()
    expect(screen.getByText('Could not load your Pocket ID link.')).toBeInTheDocument()
  })
})
