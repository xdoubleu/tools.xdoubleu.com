import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { Code, ConnectError } from '@connectrpc/connect'

const mockCreate = vi.fn()
const mockUpdate = vi.fn()
const mockRegenerate = vi.fn()
vi.mock('@/hooks/useFactory', () => ({
  useFactoryActions: vi.fn(() => ({
    createRepo: mockCreate,
    updateRepo: mockUpdate,
    regenerateAlertSecret: mockRegenerate
  }))
}))

import RepoDialog from '@/components/factory/RepoDialog'
import { RepoSchema } from '@/lib/gen/factory/v1/factory_pb'

beforeEach(() => {
  vi.clearAllMocks()
  mockCreate.mockResolvedValue(undefined)
  mockUpdate.mockResolvedValue(undefined)
})

function fill(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } })
}

describe('RepoDialog', () => {
  it('starts a new repo with the defaults and saves what is typed', async () => {
    const onClose = vi.fn()
    render(<RepoDialog onClose={onClose} />)
    expect(screen.getByText('Add repo')).toBeInTheDocument()
    expect(screen.getByLabelText('Owner')).toHaveValue('')
    expect(screen.getByLabelText('Name')).toHaveValue('')
    expect(screen.getByLabelText('Default branch')).toHaveValue('main')
    expect(screen.queryByLabelText('Default harness')).not.toBeInTheDocument()
    expect(screen.queryByLabelText('Default model')).not.toBeInTheDocument()
    expect(screen.getByLabelText('Time limit (minutes)')).toHaveValue(60)
    expect(screen.getByLabelText('Sentry projects')).toHaveValue('')
    expect(screen.getByLabelText('Red PR label')).toHaveValue('dependencies')
    expect(screen.getByLabelText('Red PR branch prefix')).toHaveValue('claude/')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled()

    fill('Owner', 'octo')
    fill('Name', 'cat')
    fill('Default branch', 'dev')
    expect(screen.getByLabelText('Pick up Ready tasks automatically')).not.toBeChecked()
    fireEvent.click(screen.getByLabelText('Pick up Ready tasks automatically'))
    expect(screen.getByLabelText('Require a code review before merging')).not.toBeChecked()
    fireEvent.click(screen.getByLabelText('Require a code review before merging'))
    fill('Time limit (minutes)', '15')
    fill('Sentry projects', 'check-in, check-in-web')
    fill('Red PR label', 'deps')
    fill('Red PR branch prefix', 'agent/')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(mockCreate).toHaveBeenCalledWith({
        owner: 'octo',
        name: 'cat',
        defaultBranch: 'dev',
        autoPickup: true,
        requireReview: true,
        timeLimitMinutes: 15,
        sentryProjects: ['check-in', 'check-in-web'],
        redPrLabel: 'deps',
        redPrBranchPrefix: 'agent/'
      })
    )
    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(mockUpdate).not.toHaveBeenCalled()
  })

  it('edits an existing repo from its values', async () => {
    const repo = create(RepoSchema, {
      id: 'r1',
      owner: 'octo',
      name: 'cat',
      defaultBranch: 'trunk',
      autoPickup: true,
      requireReview: true,
      timeLimitMinutes: 90,
      sentryProjects: ['cat-web', 'cat-api'],
      redPrLabel: '',
      redPrBranchPrefix: 'bot/'
    })
    const onClose = vi.fn()
    render(<RepoDialog repo={repo} onClose={onClose} />)

    expect(screen.getByText('Edit repo')).toBeInTheDocument()
    expect(screen.getByLabelText('Owner')).toHaveValue('octo')
    expect(screen.getByLabelText('Name')).toHaveValue('cat')
    expect(screen.getByLabelText('Default branch')).toHaveValue('trunk')
    expect(screen.getByLabelText('Pick up Ready tasks automatically')).toBeChecked()
    expect(screen.getByLabelText('Require a code review before merging')).toBeChecked()
    expect(screen.getByLabelText('Time limit (minutes)')).toHaveValue(90)
    expect(screen.getByLabelText('Sentry projects')).toHaveValue('cat-web, cat-api')
    expect(screen.getByLabelText('Red PR label')).toHaveValue('')
    expect(screen.getByLabelText('Red PR branch prefix')).toHaveValue('bot/')

    fill('Time limit (minutes)', '30')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() =>
      expect(mockUpdate).toHaveBeenCalledWith(
        'r1',
        expect.objectContaining({ owner: 'octo', timeLimitMinutes: 30 })
      )
    )
    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(mockCreate).not.toHaveBeenCalled()
  })

  it('keeps Save off for a blank owner or name', () => {
    render(<RepoDialog onClose={vi.fn()} />)
    fill('Owner', 'octo')
    fill('Name', '   ')
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled()
    fill('Owner', '   ')
    fill('Name', 'cat')
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled()
    fill('Owner', 'octo')
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled()
  })

  it('shows progress while saving', async () => {
    let finish: () => void = () => undefined
    mockCreate.mockReturnValue(new Promise<void>((resolve) => (finish = resolve)))
    render(<RepoDialog onClose={vi.fn()} />)
    fill('Owner', 'octo')
    fill('Name', 'cat')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    expect(await screen.findByRole('button', { name: 'Saving…' })).toBeDisabled()
    finish()
  })

  it('explains a duplicate, a validation message and any other failure', async () => {
    const onClose = vi.fn()
    render(<RepoDialog onClose={onClose} />)
    fill('Owner', 'octo')
    fill('Name', 'cat')
    const save = () => fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    mockCreate.mockRejectedValueOnce(new ConnectError('exists', Code.AlreadyExists))
    save()
    expect(await screen.findByRole('alert')).toHaveTextContent('That repo is already configured.')

    mockCreate.mockRejectedValueOnce(new ConnectError('invalid owner', Code.InvalidArgument))
    save()
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('invalid owner'))

    mockCreate.mockRejectedValueOnce(new Error('network'))
    save()
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(/Couldn.t save the repo/)
    )

    expect(onClose).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled()
  })

  it('clears an earlier failure when saving again', async () => {
    mockCreate.mockRejectedValueOnce(new Error('network'))
    render(<RepoDialog onClose={vi.fn()} />)
    fill('Owner', 'octo')
    fill('Name', 'cat')
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await screen.findByRole('alert')

    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
  })

  it('handles the form submit itself, without a page reload', () => {
    render(<RepoDialog onClose={vi.fn()} />)
    const form = screen.getByLabelText('Owner').closest('form')
    if (!form) throw new Error('no form')
    // fireEvent returns false when the handler called preventDefault.
    expect(fireEvent.submit(form)).toBe(false)
  })

  it('cancels or closes without saving', () => {
    const onClose = vi.fn()
    render(<RepoDialog onClose={onClose} />)
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' })
    expect(onClose).toHaveBeenCalledTimes(2)
    expect(mockCreate).not.toHaveBeenCalled()
  })

  it('only saves a whole-number time limit from 1 to 1440', () => {
    render(<RepoDialog onClose={vi.fn()} />)
    fill('Owner', 'octo')
    fill('Name', 'cat')
    const save = screen.getByRole('button', { name: 'Save' })
    expect(screen.queryByText('Enter a whole number from 1 to 1440.')).not.toBeInTheDocument()

    for (const bad of ['', '  ', '0', '-5', '1441', '1.5', 'abc']) {
      fill('Time limit (minutes)', bad)
      expect(save, bad).toBeDisabled()
      expect(screen.getByText('Enter a whole number from 1 to 1440.')).toBeInTheDocument()
    }
    for (const ok of ['1', '1440', '90']) {
      fill('Time limit (minutes)', ok)
      expect(save, ok).toBeEnabled()
    }
  })

  it('shows the alert webhook of an existing repo and its new secret once', async () => {
    mockRegenerate.mockResolvedValue('wk_new')
    const repo = create(RepoSchema, { id: 'r-1', owner: 'octo', name: 'cat', timeLimitMinutes: 60 })
    render(<RepoDialog repo={repo} onClose={vi.fn()} />)
    expect(screen.getByLabelText('Alert webhook URL')).toHaveValue(
      `${window.location.origin}/api/factory/alerts/r-1`
    )
    expect(screen.queryByLabelText('Alert webhook secret')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Generate secret' }))
    expect(await screen.findByLabelText('Alert webhook secret')).toHaveValue('wk_new')
    expect(mockRegenerate).toHaveBeenCalledWith('r-1')
    expect(screen.getByRole('button', { name: 'Regenerate secret' })).toBeInTheDocument()
  })

  it('says so when the alert secret could not be generated', async () => {
    mockRegenerate.mockRejectedValue(new Error('boom'))
    const repo = create(RepoSchema, { id: 'r-1', owner: 'octo', name: 'cat', timeLimitMinutes: 60 })
    render(<RepoDialog repo={repo} onClose={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'Generate secret' }))
    expect(await screen.findByRole('alert')).toHaveTextContent("Couldn't generate")
  })

  it('offers no alert webhook before the repo exists', () => {
    render(<RepoDialog onClose={vi.fn()} />)
    expect(screen.queryByLabelText('Alert webhook URL')).not.toBeInTheDocument()
  })
})
