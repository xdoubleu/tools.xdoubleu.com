import { act, render, screen, fireEvent, waitFor, within } from '@testing-library/react'

const inviteToFamily = vi.fn().mockResolvedValue({})
const acceptFamilyInvite = vi.fn().mockResolvedValue({})
const declineFamilyInvite = vi.fn().mockResolvedValue({})
const leaveFamily = vi.fn().mockResolvedValue({})

type MockDataMember = { userId: string; email: string; displayName?: string }

type MockDataIncomingInvite = { id?: string; fromUserId: string; fromEmail: string }

type MockData = {
  members: MockDataMember[]
  incomingInvite?: MockDataIncomingInvite | undefined
}

let mockData: MockData = { members: [], incomingInvite: undefined }
let mockIsLoading = false
let mockError: Error | undefined

vi.mock('@/hooks/useFamily', () => ({
  useFamily: () => ({
    data: mockData,
    isLoading: mockIsLoading,
    error: mockError
  }),
  useInviteToFamily: () => inviteToFamily,
  useAcceptFamilyInvite: () => acceptFamilyInvite,
  useDeclineFamilyInvite: () => declineFamilyInvite,
  useLeaveFamily: () => leaveFamily
}))

vi.mock('swr', () => ({ __esModule: true, mutate: vi.fn() }))

import FamilyPageClient from '@/components/family/FamilyPageClient'

beforeEach(() => {
  vi.clearAllMocks()
  mockData = { members: [], incomingInvite: undefined }
  mockIsLoading = false
  mockError = undefined
})

describe('FamilyPageClient', () => {
  it('shows a loading state', () => {
    mockIsLoading = true
    render(<FamilyPageClient />)
    expect(screen.getByText('Loading…')).toBeInTheDocument()
  })

  it('shows an error state', () => {
    mockError = new Error('boom')
    render(<FamilyPageClient />)
    expect(screen.getByText('Failed to load family.')).toBeInTheDocument()
  })

  it('shows a solo-family message when there are no members', () => {
    render(<FamilyPageClient />)
    expect(screen.getByText(/Just you for now/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Leave family/ })).not.toBeInTheDocument()
  })

  it('lists members and offers to leave', () => {
    mockData = {
      members: [{ userId: 'u1', email: 'partner@example.com' }],
      incomingInvite: undefined
    }
    render(<FamilyPageClient />)
    expect(screen.getByText('partner@example.com')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Leave family/ })).toBeInTheDocument()
  })

  it('sends an invite by email', async () => {
    render(<FamilyPageClient />)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    fireEvent.change(screen.getByPlaceholderText('Email address'), {
      target: { value: 'friend@example.com' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Invite' }))

    await waitFor(() => expect(inviteToFamily).toHaveBeenCalledWith('friend@example.com'))
  })

  it('shows an error when the invite fails', async () => {
    inviteToFamily.mockRejectedValueOnce(new Error('nope'))
    render(<FamilyPageClient />)
    fireEvent.change(screen.getByPlaceholderText('Email address'), {
      target: { value: 'friend@example.com' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Invite' }))

    await waitFor(() =>
      expect(
        screen.getByText('Failed to send invite. Check the email and try again.')
      ).toBeInTheDocument()
    )
  })

  it('accepts an incoming invite', async () => {
    mockData = {
      members: [],
      incomingInvite: { id: 'inv-1', fromUserId: 'u2', fromEmail: 'sender@example.com' }
    }
    render(<FamilyPageClient />)
    expect(screen.getByText(/sender@example.com invited you/)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Accept' }))
    await waitFor(() => expect(acceptFamilyInvite).toHaveBeenCalledWith('inv-1'))
  })

  it('declines an incoming invite', async () => {
    mockData = {
      members: [],
      incomingInvite: { fromUserId: 'u2', fromEmail: 'sender@example.com' }
    }
    render(<FamilyPageClient />)

    fireEvent.click(screen.getByRole('button', { name: 'Decline' }))
    await waitFor(() => expect(declineFamilyInvite).toHaveBeenCalled())
  })

  it('shows progress while an invite is sent', async () => {
    let resolve!: () => void
    inviteToFamily.mockReturnValueOnce(new Promise<void>((r) => (resolve = r)))
    render(<FamilyPageClient />)
    fireEvent.change(screen.getByPlaceholderText('Email address'), {
      target: { value: 'friend@example.com' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Invite' }))
    expect(await screen.findByRole('button', { name: 'Inviting…' })).toBeDisabled()
    await act(async () => resolve())
  })

  it('shows a member display name in place of the email', () => {
    mockData = {
      members: [{ userId: 'u1', email: 'partner@example.com', displayName: 'Partner' }],
      incomingInvite: undefined
    }
    render(<FamilyPageClient />)
    expect(screen.getByText('Partner')).toBeInTheDocument()
    expect(screen.queryByText('partner@example.com')).not.toBeInTheDocument()
  })

  it('leaves the family', async () => {
    mockData = {
      members: [{ userId: 'u1', email: 'partner@example.com' }],
      incomingInvite: undefined
    }
    render(<FamilyPageClient />)

    fireEvent.click(screen.getByRole('button', { name: /Leave family/ }))
    expect(leaveFamily).not.toHaveBeenCalled()
    const dialog = screen.getByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Leave family' }))
    await waitFor(() => expect(leaveFamily).toHaveBeenCalled())
  })
})
