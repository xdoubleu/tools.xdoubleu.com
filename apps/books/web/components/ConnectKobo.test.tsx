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
  it('connects the Kobo that is plugged in', async () => {
    render(<ConnectKobo leave={leave} />)
    await press('Connect')
    await waitFor(() => expect(leave).toHaveBeenCalledWith('/settings?kobo=connected'))
    const { volumePath, serial } = kobo
    expect(sent).toEqual([
      ['/settings/kobos', { step: 'connect', name: 'Kobo (…1234)', serial }],
      [`${HELPER}/configure`, { syncUrl: 'https://books.example/books/kobo/secret', volumePath }]
    ])
  })

  it('undoes only the new connection when the Kobo can’t be changed', async () => {
    replies[`${HELPER}/configure`] = { status: 500, body: { error: 'the disk is full' } }
    render(<ConnectKobo leave={leave} />)
    await press('Connect')
    expect(await screen.findByText('the disk is full')).toBeInTheDocument()
    expect(sent.at(-1)).toEqual(['/settings/kobos', { step: 'undo', id: 'd1' }])
    expect(leave).not.toHaveBeenCalled()
    expect(screen.getByRole('button', { name: 'Connect' })).toBeEnabled()
  })

  it.each([
    [{ status: 422, body: { error: 'Not that name.' } }, 'Not that name.'],
    [{ status: 502 }, 'That didn’t work (502).']
  ])('leaves the Kobo alone when Books refuses', async (reply, says) => {
    replies['/settings/kobos'] = reply
    render(<ConnectKobo leave={leave} />)
    await press('Connect')
    expect(await screen.findByText(says)).toBeInTheDocument()
    expect(sent).toHaveLength(1)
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
      'https://tools.xdoubleu.com/downloads/kobo-gateway.dmg'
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
})
