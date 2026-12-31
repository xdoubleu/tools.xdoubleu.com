import { render, screen, waitFor } from '@testing-library/react'
import KoboGatewayCallback from './KoboGatewayCallback'

const HELPER = 'https://127.0.0.1:41132'
const leave = vi.fn()

beforeEach(() => {
  leave.mockClear()
})
afterEach(() => vi.unstubAllGlobals())

it('gives the key to the Kobo Gateway and returns to settings', async () => {
  const fetchMock = vi.fn(async () => Response.json({ updateKey: true }))
  vi.stubGlobal('fetch', fetchMock)
  render(<KoboGatewayCallback token="key-123" leave={leave} />)
  expect(screen.getByText('Setting up Kobo Gateway updates…')).toBeInTheDocument()
  await waitFor(() => expect(leave).toHaveBeenCalledWith('/settings?kobo=gateway-key'))
  expect(fetchMock).toHaveBeenCalledWith(
    `${HELPER}/key`,
    expect.objectContaining({ method: 'POST', body: JSON.stringify({ token: 'key-123' }) })
  )
})

it('shows what the gateway says when it refuses', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => Response.json({ error: 'no access' }, { status: 500 }))
  )
  render(<KoboGatewayCallback token="key-123" leave={leave} />)
  expect(await screen.findByText(/no access/)).toBeInTheDocument()
  expect(leave).not.toHaveBeenCalled()
})

it('falls back when the gateway cannot be reached', async () => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async () => {
      throw 'stopped'
    })
  )
  render(<KoboGatewayCallback token="key-123" leave={leave} />)
  expect(await screen.findByText(/That didn’t work\./)).toBeInTheDocument()
})

it('stops when the page closes before the gateway answers', async () => {
  let resolve: (value: Response) => void = () => {}
  vi.stubGlobal(
    'fetch',
    vi.fn(
      () =>
        new Promise<Response>((done) => {
          resolve = done
        })
    )
  )
  const { unmount } = render(<KoboGatewayCallback token="key-123" leave={leave} />)
  unmount()
  resolve(Response.json({ updateKey: true }))
  await new Promise((done) => setTimeout(done, 10))
  expect(leave).not.toHaveBeenCalled()
})

it('ignores a refusal after the page closes', async () => {
  let reject: (reason: unknown) => void = () => {}
  vi.stubGlobal(
    'fetch',
    vi.fn(
      () =>
        new Promise<Response>((_, fail) => {
          reject = fail
        })
    )
  )
  const { unmount } = render(<KoboGatewayCallback token="key-123" leave={leave} />)
  unmount()
  reject(new Error('closed'))
  await new Promise((done) => setTimeout(done, 10))
  expect(leave).not.toHaveBeenCalled()
})
