import 'fake-indexeddb/auto'
import { fireEvent, render, screen } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { Answer, PollOptionSchema, VoteSchema } from '@/lib/gen/polls/v1/polls_pb'

const h = vi.hoisted(() => ({
  polls: { data: undefined, error: undefined, isLoading: false } as Record<string, unknown>,
  poll: { data: undefined, error: undefined, isLoading: false } as Record<string, unknown>,
  shared: { data: undefined, error: undefined, isLoading: false } as Record<string, unknown>,
  createPoll: vi.fn(),
  setDeadline: vi.fn(),
  close: vi.fn(),
  cast: vi.fn(),
  update: vi.fn(),
  push: vi.fn(),
  copy: vi.fn()
}))
vi.mock('@/hooks/usePolls', () => ({
  usePolls: () => h.polls,
  usePoll: () => h.poll,
  useSharedPoll: () => h.shared,
  useCreatePoll: () => h.createPoll,
  usePollActions: () => ({ setDeadline: h.setDeadline, close: h.close }),
  useVoteActions: () => ({ cast: h.cast, update: h.update })
}))
vi.mock('@/hooks/useCopyFeedback', () => ({
  useCopyFeedback: () => ({ copy: h.copy, copied: false, failed: false })
}))
vi.mock('@/hooks/navigation', () => ({
  useRouter: () => ({ push: h.push }),
  useRouteParams: () => ({ id: 'p1', token: 'tok' })
}))

import CreatePollClient, { optionInstants } from '@/components/polls/CreatePollClient'
import PollClient from '@/components/polls/PollClient'
import PollsListClient from '@/components/polls/PollsListClient'
import { loadStoredVote, saveStoredVote } from '@/lib/polls/votes'
import SharedPollClient from '@/components/polls/SharedPollClient'
import ResultsGrid from '@/components/polls/ResultsGrid'

const options = [
  { id: 'o1', startsAt: '2026-12-01T18:00:00Z' },
  { id: 'o2', startsAt: '2026-12-02T18:00:00Z' }
]
const vote = {
  id: 'v1',
  name: 'Sam',
  answers: [
    { optionId: 'o1', answer: Answer.YES },
    { optionId: 'o2', answer: Answer.NO }
  ]
}

beforeEach(async () => {
  vi.clearAllMocks()
  await new Promise((resolve) => {
    indexedDB.deleteDatabase('polls').onsuccess = resolve
  })
  h.polls = { data: undefined, error: undefined, isLoading: false }
  h.poll = { data: undefined, error: undefined, isLoading: false }
  h.shared = { data: undefined, error: undefined, isLoading: false }
})

describe('optionInstants', () => {
  it('rejects none and duplicates, ignores blanks', () => {
    expect(optionInstants(['', ''])).toHaveProperty('error')
    expect(optionInstants(['2026-12-01T18:00', '2026-12-01T18:00'])).toHaveProperty('error')
    const ok = optionInstants(['', '2026-12-01T18:00'])
    expect(ok).toHaveProperty('instants')
  })
})

describe('PollsListClient', () => {
  it('shows empty, loading and error states', () => {
    h.polls = { data: { polls: [] } }
    const { rerender } = render(<PollsListClient />)
    expect(screen.getByText(/No polls yet/)).toBeInTheDocument()
    h.polls = { isLoading: true }
    rerender(<PollsListClient />)
    expect(screen.getByText(/Loading polls/)).toBeInTheDocument()
    h.polls = { error: new Error('x') }
    rerender(<PollsListClient />)
    expect(screen.getByText(/Failed to load polls/)).toBeInTheDocument()
  })

  it('lists polls with their vote count', () => {
    h.polls = {
      data: {
        polls: [{ id: 'p1', title: 'Game night', voteCount: 2, createdAt: '2026-11-01T10:00:00Z' }]
      }
    }
    render(<PollsListClient />)
    expect(screen.getByText('Game night')).toBeInTheDocument()
    expect(screen.getByText(/2 votes/)).toBeInTheDocument()
  })
})

describe('CreatePollClient', () => {
  it('creates a poll and opens it', async () => {
    h.createPoll.mockResolvedValue({ id: 'p9' })
    render(<CreatePollClient />)
    expect(screen.getByRole('button', { name: 'Create poll' })).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: ' Game night ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create poll' }))
    expect(screen.getByText('Add at least one date and time.')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Add option' }))
    fireEvent.change(screen.getByLabelText('Option 1'), { target: { value: '2026-12-01T18:00' } })
    fireEvent.change(screen.getByLabelText('Option 2'), { target: { value: '2026-12-02T18:00' } })
    fireEvent.click(screen.getByRole('button', { name: 'Remove option 2' }))
    fireEvent.click(screen.getByRole('button', { name: 'Create poll' }))
    await vi.waitFor(() => expect(h.push).toHaveBeenCalledWith('/polls/p9'))
    expect(h.createPoll).toHaveBeenCalledWith(
      'Game night',
      [new Date('2026-12-01T18:00').toISOString()],
      false,
      ''
    )
  })

  it('sends the optional deadline', async () => {
    h.createPoll.mockResolvedValue({ id: 'p9' })
    render(<CreatePollClient />)
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'x' } })
    fireEvent.change(screen.getByLabelText('Option 1'), { target: { value: '2026-12-01T18:00' } })
    fireEvent.change(screen.getByLabelText('Deadline (optional)'), {
      target: { value: '2026-11-30T12:00' }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Create poll' }))
    await vi.waitFor(() => expect(h.push).toHaveBeenCalledWith('/polls/p9'))
    expect(h.createPoll).toHaveBeenCalledWith(
      'x',
      [new Date('2026-12-01T18:00').toISOString()],
      false,
      new Date('2026-11-30T12:00').toISOString()
    )
  })

  it('can hide participants', async () => {
    h.createPoll.mockResolvedValue({ id: 'p9' })
    render(<CreatePollClient />)
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'x' } })
    fireEvent.change(screen.getByLabelText('Option 1'), { target: { value: '2026-12-01T18:00' } })
    fireEvent.click(screen.getByLabelText(/Hide voters/))
    fireEvent.click(screen.getByRole('button', { name: 'Create poll' }))
    await vi.waitFor(() =>
      expect(h.createPoll).toHaveBeenCalledWith('x', expect.any(Array), true, '')
    )
  })

  it('shows a failure', async () => {
    h.createPoll.mockRejectedValue(new Error('no'))
    render(<CreatePollClient />)
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'x' } })
    fireEvent.change(screen.getByLabelText('Option 1'), { target: { value: '2026-12-01T18:00' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create poll' }))
    expect(await screen.findByText('Could not create the poll.')).toBeInTheDocument()
  })
})

describe('PollClient', () => {
  it('copies the share link and shows the results grid', () => {
    h.poll = {
      data: { poll: { id: 'p1', title: 'Game night', shareToken: 'tok', options, votes: [vote] } }
    }
    render(<PollClient />)
    fireEvent.click(screen.getByRole('button', { name: /Copy share link/ }))
    expect(h.copy).toHaveBeenCalledWith(`${window.location.origin}/polls/vote/tok`)
    expect(screen.getByText('Sam')).toBeInTheDocument()
    expect(screen.getByText('1 yes · 0 maybe · 0 no')).toBeInTheDocument()
  })

  it('saves a new deadline, then closes by hand', async () => {
    h.poll = {
      data: {
        poll: {
          id: 'p1',
          title: 'T',
          shareToken: 'tok',
          options,
          votes: [vote],
          closesAt: '2030-01-01T10:00:00Z',
          closed: false
        }
      }
    }
    h.setDeadline.mockResolvedValue(undefined)
    h.close.mockResolvedValue(undefined)
    render(<PollClient />)
    const save = screen.getByRole('button', { name: 'Save deadline' })
    expect(save).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Deadline'), { target: { value: '2031-02-03T04:05' } })
    fireEvent.click(save)
    await vi.waitFor(() =>
      expect(h.setDeadline).toHaveBeenCalledWith(new Date('2031-02-03T04:05').toISOString())
    )
    // The field follows the poll again once saved.
    await vi.waitFor(() =>
      expect(screen.getByLabelText('Deadline')).not.toHaveValue('2031-02-03T04:05')
    )
    fireEvent.change(screen.getByLabelText('Deadline'), { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save deadline' }))
    await vi.waitFor(() => expect(h.setDeadline).toHaveBeenLastCalledWith(''))

    const close = screen.getByRole('button', { name: 'Close poll now' })
    await vi.waitFor(() => expect(close).toBeEnabled())
    fireEvent.click(close)
    await vi.waitFor(() => expect(h.close).toHaveBeenCalled())
  })

  it('reports a failed close', async () => {
    h.poll = {
      data: { poll: { id: 'p1', title: 'T', shareToken: 'tok', options, votes: [], closesAt: '' } }
    }
    h.close.mockRejectedValue(new Error('no'))
    render(<PollClient />)
    fireEvent.click(screen.getByRole('button', { name: 'Close poll now' }))
    expect(await screen.findByText('Could not close the poll.')).toBeInTheDocument()
  })

  it('shows a closed poll with its winner', () => {
    h.poll = {
      data: {
        poll: {
          id: 'p1',
          title: 'T',
          shareToken: 'tok',
          options,
          votes: [vote],
          closed: true,
          closesAt: '',
          winnerOptionIds: ['o1']
        }
      }
    }
    render(<PollClient />)
    expect(screen.getByText(/This poll is closed/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Close poll now' })).not.toBeInTheDocument()
    expect(screen.getAllByText('Winner')).toHaveLength(1)
  })

  it('invites sharing when nobody voted, and reports states', () => {
    h.poll = { data: { poll: { id: 'p1', title: 'T', shareToken: 'tok', options, votes: [] } } }
    const { rerender } = render(<PollClient />)
    expect(screen.getByText(/No votes yet/)).toBeInTheDocument()
    h.poll = { error: new Error('x') }
    rerender(<PollClient />)
    expect(screen.getByText(/Failed to load poll/)).toBeInTheDocument()
    h.poll = { isLoading: true }
    rerender(<PollClient />)
    expect(screen.getByText(/Loading poll/)).toBeInTheDocument()
  })
})

describe('SharedPollClient', () => {
  const poll = { title: 'Game night', options, votes: [vote] }

  it('shows only counts when participants are hidden', async () => {
    h.shared = {
      data: {
        poll: {
          ...poll,
          votes: [],
          hideParticipants: true,
          tallies: [{ optionId: 'o1', yes: 2, maybe: 1, no: 0 }]
        }
      }
    }
    render(<SharedPollClient />)
    expect(await screen.findByText('2 yes · 1 maybe · 0 no')).toBeInTheDocument()
    expect(screen.getByText('0 yes · 0 maybe · 0 no')).toBeInTheDocument()
  })

  it('casts a vote and remembers it', async () => {
    h.shared = { data: { poll: { ...poll, votes: [] } } }
    h.cast.mockResolvedValue({ vote: { id: 'v7' }, voteSecret: 'sec' })
    render(<SharedPollClient />)
    const submit = await screen.findByRole('button', { name: 'Submit vote' })
    expect(submit).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Your name'), { target: { value: ' Alex ' } })
    for (const yes of screen.getAllByRole('tab', { name: 'Yes' })) fireEvent.click(yes)
    fireEvent.click(submit)
    await vi.waitFor(() => expect(h.cast).toHaveBeenCalled())
    expect(h.cast).toHaveBeenCalledWith('Alex', [
      { optionId: 'o1', answer: Answer.YES },
      { optionId: 'o2', answer: Answer.YES }
    ])
    expect(await screen.findByText(/Your vote is saved/)).toBeInTheDocument()
    expect(await loadStoredVote('tok')).toEqual({ voteId: 'v7', secret: 'sec' })
  })

  it('edits the browser’s own vote', async () => {
    await saveStoredVote('tok', { voteId: 'v1', secret: 'sec' })
    h.shared = { data: { poll } }
    h.update.mockResolvedValue({})
    render(<SharedPollClient />)
    expect(await screen.findByLabelText('Your name')).toHaveValue('Sam')
    fireEvent.click(await screen.findByRole('button', { name: 'Update vote' }))
    await vi.waitFor(() =>
      expect(h.update).toHaveBeenCalledWith('v1', 'sec', 'Sam', [
        { optionId: 'o1', answer: Answer.YES },
        { optionId: 'o2', answer: Answer.NO }
      ])
    )
    expect(h.cast).not.toHaveBeenCalled()
  })

  it('shows a failure', async () => {
    await saveStoredVote('tok', { voteId: 'v1', secret: 'sec' })
    h.shared = { data: { poll } }
    h.update.mockRejectedValue(new Error('no'))
    render(<SharedPollClient />)
    fireEvent.click(await screen.findByRole('button', { name: 'Update vote' }))
    expect(await screen.findByText(/Could not save your vote/)).toBeInTheDocument()
  })

  it('hides the form of a closed poll and marks the winner', async () => {
    h.shared = { data: { poll: { ...poll, closed: true, winnerOptionIds: ['o2'] } } }
    render(<SharedPollClient />)
    expect(await screen.findByText(/This poll is closed/)).toBeInTheDocument()
    expect(screen.queryByLabelText('Your name')).not.toBeInTheDocument()
    expect(screen.getAllByText('Winner')).toHaveLength(1)
  })

  it('reports loading and error', () => {
    h.shared = { error: new Error('x') }
    const { rerender } = render(<SharedPollClient />)
    expect(screen.getByText(/Failed to load poll/)).toBeInTheDocument()
    h.shared = { isLoading: true }
    rerender(<SharedPollClient />)
    expect(screen.getByText(/Loading poll/)).toBeInTheDocument()
  })
})

describe('ResultsGrid', () => {
  it('prints each answer and a dash for a missing one', () => {
    const votes = [
      create(VoteSchema, {
        id: 'a',
        name: 'Ann',
        answers: [{ optionId: 'o1', answer: Answer.MAYBE }]
      }),
      create(VoteSchema, { id: 'b', name: 'Bo', answers: [{ optionId: 'o1', answer: Answer.NO }] })
    ]
    render(<ResultsGrid options={options.map((o) => create(PollOptionSchema, o))} votes={votes} />)
    expect(screen.getByText('Maybe')).toBeInTheDocument()
    expect(screen.getAllByText('–')).toHaveLength(2)
  })
})
