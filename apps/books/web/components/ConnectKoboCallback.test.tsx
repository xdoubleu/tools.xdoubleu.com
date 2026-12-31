import { render, screen, waitFor } from '@testing-library/react'
import ConnectKoboCallback from './ConnectKoboCallback'

const HELPER = 'https://127.0.0.1:41132'
const kobo = {
  volumePath: '/Volumes/KOBOeReader',
  serial: 'N1234',
  currentEndpoint: 'https://storeapi.kobo.com'
}
const leave = vi.fn()
type Reply = { status?: number; body?: unknown }
let replies: Record<string, Reply>
let sent: [string, unknown][]

beforeEach(() => {
  leave.mockClear()
  sent = []
  replies = {
    [`${HELPER}/status`]: { body: { version: 2, release: 'a', kobos: [kobo] } },
    [`${HELPER}/configure`]: { body: {} }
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

it('sets the plugged-in Kobo to sync with the new key', async () => {
  render(
    <ConnectKoboCallback
      syncUrl="https://books.example/books/kobo/secret"
      serial="N1234"
      leave={leave}
    />
  )
  await waitFor(() => expect(leave).toHaveBeenCalledWith('/settings?kobo=connected'))
  expect(sent).toEqual([
    [
      `${HELPER}/configure`,
      { syncUrl: 'https://books.example/books/kobo/secret', volumePath: kobo.volumePath }
    ]
  ])
})

it('says when the helper or the cable is missing', async () => {
  delete replies[`${HELPER}/status`]
  const first = render(
    <ConnectKoboCallback syncUrl="https://x/books/kobo/k" serial="N1" leave={leave} />
  )
  expect(await screen.findByText(/Start the Kobo Gateway/)).toBeInTheDocument()
  first.unmount()
  replies[`${HELPER}/status`] = { body: { version: 2, release: 'a', kobos: [] } }
  const second = render(
    <ConnectKoboCallback syncUrl="https://x/books/kobo/k" serial="N1" leave={leave} />
  )
  expect(await screen.findByText(/Plug in your Kobo/)).toBeInTheDocument()
  second.unmount()
})

it('shows what the helper says when it refuses', async () => {
  replies[`${HELPER}/configure`] = { status: 500, body: { error: 'the disk is full' } }
  render(<ConnectKoboCallback syncUrl="https://x/books/kobo/k" serial="N1234" leave={leave} />)
  expect(await screen.findByText('the disk is full')).toBeInTheDocument()
  expect(leave).not.toHaveBeenCalled()
})

it('uses the only plugged-in Kobo when its serial differs, and says when it fails', async () => {
  render(<ConnectKoboCallback syncUrl="https://x/books/kobo/k" serial="OTHER" leave={leave} />)
  await waitFor(() => expect(leave).toHaveBeenCalledWith('/settings?kobo=connected'))
  leave.mockClear()
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      if (url.endsWith('/status')) return Response.json({ version: 2, release: 'a', kobos: [kobo] })
      throw 'stopped'
    })
  )
  render(<ConnectKoboCallback syncUrl="https://x/books/kobo/k" serial="N1234" leave={leave} />)
  expect(await screen.findByText('That didn’t work.')).toBeInTheDocument()
})

it('stops when the page closes before the helper answers', async () => {
  const { unmount } = render(
    <ConnectKoboCallback syncUrl="https://x/books/kobo/k" serial="N1234" leave={leave} />
  )
  unmount()
  await new Promise((resolve) => setTimeout(resolve, 10))
  expect(leave).not.toHaveBeenCalled()
})
