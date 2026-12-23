import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'

vi.mock('@/hooks/useFactory', () => ({ useFactoryRepos: vi.fn(), useFactoryActions: vi.fn() }))

type RepoDialogRepo = { name: string }

type RepoDialogProps = { repo?: RepoDialogRepo; onClose: () => void }
vi.mock('@/components/factory/RepoDialog', () => ({
  __esModule: true,
  default: ({ repo, onClose }: RepoDialogProps) => (
    <div data-testid="dialog" data-repo={repo?.name ?? 'new'} onClick={onClose} />
  )
}))

import ReposClient from '@/components/factory/ReposClient'
import { useFactoryActions, useFactoryRepos } from '@/hooks/useFactory'
import { GitHubAccess, ListReposResponseSchema, RepoSchema } from '@/lib/gen/factory/v1/factory_pb'

type MockReposValue = { data?: unknown; error?: Error; isLoading?: boolean }

function mockRepos(value: MockReposValue) {
  // @ts-expect-error -- partial SWRResponse
  vi.mocked(useFactoryRepos).mockReturnValue({ isLoading: false, ...value })
}

const list = create(ListReposResponseSchema, {
  repos: [
    create(RepoSchema, {
      id: 'r1',
      owner: 'octo',
      name: 'cat',
      defaultBranch: 'main',
      timeLimitMinutes: 60
    }),
    create(RepoSchema, {
      id: 'r2',
      owner: 'octo',
      name: 'dog',
      defaultBranch: 'dev',
      timeLimitMinutes: 15
    })
  ]
})

const archiveRepo = vi.fn()

beforeEach(() => {
  vi.clearAllMocks()
  archiveRepo.mockResolvedValue(undefined)
  // @ts-expect-error -- partial actions
  vi.mocked(useFactoryActions).mockReturnValue({ archiveRepo })
})

describe('ReposClient', () => {
  it('lists each repo with its branch and time limit', () => {
    mockRepos({ data: list })
    render(<ReposClient />)
    expect(screen.getByText('octo/cat')).toBeInTheDocument()
    expect(screen.getByText('main · 60 min')).toBeInTheDocument()
    expect(screen.getByText('octo/dog')).toBeInTheDocument()
    expect(screen.getByText('dev · 15 min')).toBeInTheDocument()
    expect(screen.getByRole('tablist', { name: 'Factory sections' })).toBeInTheDocument()
  })

  it('shows whether the GitHub App covers each repo, with the fix link', () => {
    mockRepos({
      data: create(ListReposResponseSchema, {
        repos: [
          create(RepoSchema, {
            id: 'r1',
            owner: 'octo',
            name: 'cat',
            githubAccess: GitHubAccess.COVERED
          }),
          create(RepoSchema, {
            id: 'r2',
            owner: 'octo',
            name: 'dog',
            githubAccess: GitHubAccess.NOT_COVERED,
            githubInstallUrl: 'https://github.com/settings/installations/1'
          }),
          create(RepoSchema, {
            id: 'r3',
            owner: 'octo',
            name: 'cow',
            githubAccess: GitHubAccess.NOT_COVERED
          }),
          create(RepoSchema, { id: 'r4', owner: 'octo', name: 'owl' })
        ]
      })
    })
    render(<ReposClient />)
    expect(screen.getAllByText('GitHub App installed')).toHaveLength(1)
    expect(screen.getAllByText('Not installed on GitHub')).toHaveLength(2)
    expect(screen.getByRole('link', { name: 'Add it on GitHub' })).toHaveAttribute(
      'href',
      'https://github.com/settings/installations/1'
    )
  })

  it('shows loading, error and empty states', () => {
    mockRepos({ isLoading: true })
    const { unmount } = render(<ReposClient />)
    expect(screen.getByText(/Loading repos/)).toBeInTheDocument()
    unmount()

    mockRepos({ error: new Error('boom') })
    const second = render(<ReposClient />)
    expect(screen.getByText(/Failed to load repos/)).toBeInTheDocument()
    second.unmount()

    mockRepos({ data: create(ListReposResponseSchema, {}) })
    render(<ReposClient />)
    expect(screen.getByText('No repos yet.')).toBeInTheDocument()
    expect(screen.queryByRole('list')).not.toBeInTheDocument()
  })

  it('shows neither error nor spinner beside data', () => {
    mockRepos({ data: list, error: new Error('refetch'), isLoading: true })
    render(<ReposClient />)
    expect(screen.queryByText(/Failed to load/)).not.toBeInTheDocument()
    expect(screen.queryByText(/Loading repos/)).not.toBeInTheDocument()
    expect(screen.queryByText('No repos yet.')).not.toBeInTheDocument()
  })

  it('opens the sheet to add a repo and closes it again', () => {
    mockRepos({ data: list })
    render(<ReposClient />)
    expect(screen.queryByTestId('dialog')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Add repo' }))
    expect(screen.getByTestId('dialog')).toHaveAttribute('data-repo', 'new')

    fireEvent.click(screen.getByTestId('dialog'))
    expect(screen.queryByTestId('dialog')).not.toBeInTheDocument()
  })

  it('opens the sheet to edit the chosen repo', () => {
    mockRepos({ data: list })
    render(<ReposClient />)
    fireEvent.click(screen.getAllByRole('button', { name: 'Edit' })[1])
    expect(screen.getByTestId('dialog')).toHaveAttribute('data-repo', 'dog')
  })

  it('removes a repo only after the confirm names what happens', async () => {
    mockRepos({ data: list })
    render(<ReposClient />)
    fireEvent.click(screen.getAllByRole('button', { name: 'Remove' })[1])
    expect(screen.getByText('Remove octo/dog?')).toBeInTheDocument()
    expect(screen.getByText(/routines are disabled/)).toBeInTheDocument()
    expect(archiveRepo).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: 'Remove repo' }))
    await waitFor(() => expect(archiveRepo).toHaveBeenCalledWith('r2'))
    await waitFor(() => expect(screen.queryByText('Remove octo/dog?')).not.toBeInTheDocument())
  })

  it('keeps the confirm closed on cancel and shows a failure', async () => {
    mockRepos({ data: list })
    archiveRepo.mockRejectedValue(new Error('boom'))
    render(<ReposClient />)
    fireEvent.click(screen.getAllByRole('button', { name: 'Remove' })[0])
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(archiveRepo).not.toHaveBeenCalled()
    fireEvent.click(screen.getAllByRole('button', { name: 'Remove' })[0])
    fireEvent.click(screen.getByRole('button', { name: 'Remove repo' }))
    expect(await screen.findByText("Couldn't remove the repo. Try again.")).toBeInTheDocument()
  })
})
