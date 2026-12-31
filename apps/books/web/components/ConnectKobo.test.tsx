import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import ConnectKobo from './ConnectKobo'

const HELPER = 'https://127.0.0.1:41132'
const STORE = 'https://storeapi.kobo.com'
const kobo = { volumePath: '/Volumes/KOBOeReader', serial: 'N1234', currentEndpoint: STORE }

type Reply = { status?: number; body?: unknown }

let replies: Record<string, Reply>
let sent: [string, unknown][]
const leave = vi.fn()

beforeEach(() => {
  leave.mockClear()
  window.__ENV__ = {
    API_URL: '',
    SENTRY_DSN_WEB: '',
    RELEASE: '',
    KOBO_GATEWAY_RELEASE: 'a',
    POSTHOG_KEY: '',
    POSTHOG_HOST: '',
    POCKET_ID: ''
  }
  sent = []
  replies = {
    [`${HELPER}/status`]: { body: { version: 2, release: 'a', kobos: [kobo] } },
    [`${HELPER}/configure`]: { body: {} },
    [`${HELPER}/revert`]: { body: {} },
    [`${HELPER}/update`]: { body: {} },
    '/settings/kobos': { body: { id: 'd1', url: 'https://books.example/books/kobo/secret' } }
  }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      if (init?.method === 'POST') sent.push([url, JSON.parse(String(init.body))])
      const reply = replies[url]
      if (!reply) throw new TypeError('Failed to fetch')
      return Response.json(reply.body ?? {}, { status: reply.status })
    })
  )
})
afterEach(() => vi.unstubAllGlobals())

const status = (body: object) => {
  replies[`${HELPER}/status`] = { body: { version: 2, release: 'a', kobos: [kobo], ...body } }
}
const press = async (name: string) => fireEvent.click(await screen.findByRole('button', { name }))

describe('ConnectKobo', () => {
  it('offers Connect through Pocket ID for the Kobo that is plugged in', async () => {
    const { container } = render(<ConnectKobo leave={leave} />)
    await screen.findByRole('button', { name: 'Connect' })
    const form = container.querySelector('form')
    expect(form).toHaveAttribute('action', '/kobo/connect')
    expect(form).toHaveAttribute('method', 'post')
    expect(screen.getByDisplayValue('N1234')).toHaveAttribute('name', 'serial')
    expect(screen.getByDisplayValue('Kobo (…1234)')).toHaveAttribute('name', 'name')
    expect(screen.getByRole('button', { name: 'Connect' })).toHaveAttribute('type', 'submit')
    expect(sent).toEqual([])
  })

  it.each([window.location.origin, 'https://tools.xdoubleu.com'])(
    'restores a Kobo that syncs with %s',
    async (ours) => {
      status({ kobos: [{ ...kobo, currentEndpoint: `${ours}/books/kobo/secret` }] })
      render(<ConnectKobo leave={leave} />)
      await press('Back to only the Kobo store')
      await waitFor(() => expect(leave).toHaveBeenCalledWith('/settings?kobo=restored'))
      expect(sent).toEqual([
        [`${HELPER}/revert`, { targetEndpoint: STORE, volumePath: kobo.volumePath }],
        ['/settings/kobos', { step: 'forget', serial: kobo.serial }]
      ])
    }
  )

  it('asks for a cable, and sees a Kobo that is plugged in later', async () => {
    status({ kobos: [] })
    render(<ConnectKobo leave={leave} />)
    expect(await screen.findByText(/Plug in your Kobo/)).toBeInTheDocument()
    status({})
    expect(
      await screen.findByRole('button', { name: 'Connect' }, { timeout: 4000 })
    ).toBeInTheDocument()
  })

  it('offers the helper when it doesn’t run', async () => {
    delete replies[`${HELPER}/status`]
    const { unmount } = render(<ConnectKobo leave={leave} />)
    expect(screen.getByText('Looking for a Kobo…')).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'Download the Kobo helper' })).toHaveAttribute(
      'href',
      '/downloads/kobo-gateway.dmg'
    )
    unmount()
  })

  it('has an old helper update itself first', async () => {
    status({ version: 1 })
    replies[`${HELPER}/update`] = { status: 500, body: { error: 'no' } }
    render(<ConnectKobo leave={leave} />)
    expect(await screen.findByText('Updating the Kobo helper…')).toBeInTheDocument()
    expect(await screen.findByText(/couldn’t update itself/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Connect' })).toBeNull()
  })

  it('updates a helper whose release differs from the bundled one', async () => {
    window.__ENV__.KOBO_GATEWAY_RELEASE = 'new'
    status({ release: 'old' })
    render(<ConnectKobo leave={leave} />)
    await waitFor(() => expect(sent).toContainEqual([`${HELPER}/update`, {}]))
    expect(screen.queryByRole('button', { name: 'Connect' })).toBeNull()
  })
})
