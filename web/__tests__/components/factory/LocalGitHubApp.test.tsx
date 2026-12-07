import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { SWRConfig } from 'swr'

import LocalGitHubApp from '@/components/factory/LocalGitHubApp'

const fetchMock = vi.fn()

function reply(body: unknown, status = 200) {
  fetchMock.mockResolvedValueOnce({
    ok: status < 400,
    json: async () => body,
    text: async () => (typeof body === 'string' ? body : JSON.stringify(body))
  })
}

function renderDialog(onClose = vi.fn()) {
  render(
    <SWRConfig value={{ provider: () => new Map(), dedupingInterval: 0 }}>
      <LocalGitHubApp onClose={onClose} />
    </SWRConfig>
  )
  return onClose
}

beforeEach(() => {
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('LocalGitHubApp', () => {
  it('says why tracking is off until an App is saved', async () => {
    reply({ configured: false, webhook: false, reason: 'Tracking is off: no GitHub App.' })
    renderDialog()
    expect(await screen.findByText('Tracking is off: no GitHub App.')).toBeInTheDocument()
    expect(screen.getByText('Not set')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Save App' })).toBeDisabled()
  })

  it('saves the id, key and webhook secret, then clears the key', async () => {
    reply({ configured: false, webhook: false, reason: 'off' })
    renderDialog()
    await screen.findByText('off')

    fireEvent.change(screen.getByLabelText('App id'), { target: { value: '42' } })
    fireEvent.change(screen.getByLabelText('Private key (PEM)'), { target: { value: 'PEM' } })
    fireEvent.change(screen.getByLabelText('Webhook secret (optional)'), {
      target: { value: 's3' }
    })
    reply({ configured: true, appId: '42', webhook: true })
    fireEvent.click(screen.getByRole('button', { name: 'Save App' }))

    expect(await screen.findByText('App 42')).toBeInTheDocument()
    const put = fetchMock.mock.calls[1]
    expect(put[0]).toBe('/local/github-app')
    expect(put[1].method).toBe('PUT')
    expect(JSON.parse(put[1].body)).toEqual({ appId: '42', privateKey: 'PEM', webhookSecret: 's3' })
    expect(screen.getByLabelText('Private key (PEM)')).toHaveValue('')
    expect(screen.getByText(/The webhook is on/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Replace App' })).toBeInTheDocument()
  })

  it('notes polling when no webhook secret is set', async () => {
    reply({ configured: true, appId: '7', webhook: false })
    renderDialog()
    expect(await screen.findByText(/polled every few minutes/)).toBeInTheDocument()
  })

  it('shows what the board refused', async () => {
    reply({ configured: false, webhook: false, reason: 'off' })
    renderDialog()
    await screen.findByText('off')
    fireEvent.change(screen.getByLabelText('App id'), { target: { value: '42' } })
    fireEvent.change(screen.getByLabelText('Private key (PEM)'), { target: { value: 'bad' } })
    reply('the App id or private key is not valid', 400)
    fireEvent.click(screen.getByRole('button', { name: 'Save App' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('not valid')
    await waitFor(() => expect(screen.getByRole('button', { name: 'Save App' })).toBeEnabled())
  })

  it('falls back to a generic error when the failure carries no text or is not an Error', async () => {
    reply({ configured: false, webhook: false, reason: 'off' })
    renderDialog()
    await screen.findByText('off')
    fireEvent.change(screen.getByLabelText('App id'), { target: { value: '42' } })
    fireEvent.change(screen.getByLabelText('Private key (PEM)'), { target: { value: 'k' } })
    reply('', 500)
    fireEvent.click(screen.getByRole('button', { name: 'Save App' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not save')
  })
})
