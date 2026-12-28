import { render, screen, waitFor } from '@testing-library/react'
import useSWR, { SWRConfig, unstable_serialize } from 'swr'
import { Code, ConnectError } from '@connectrpc/connect'
import { persistMiddleware, servedFromCache } from '@/lib/offline/persist'
import { applyPending } from '@/lib/offline/outbox'
import { loadEntry, saveEntry } from '@/lib/offline/store'
import { getSnapshot, markLive } from '@/lib/offline/status'

vi.mock('@/lib/offline/store', () => ({
  loadEntry: vi.fn(),
  saveEntry: vi.fn()
}))
vi.mock('@/lib/offline/outbox', () => ({
  applyPending: vi.fn(async (_key: unknown, data: unknown) => data)
}))

const mockLoad = vi.mocked(loadEntry)
const mockSave = vi.mocked(saveEntry)

type ProbeProps = {
  swrKey: string | [string, string]
  fetcher: () => Promise<string>
}

function Probe({ swrKey, fetcher }: ProbeProps) {
  const { data, error } = useSWR<string, Error>(swrKey, fetcher)
  if (error) return <span>error:{error.message}</span>
  return <span>{data ?? 'loading'}</span>
}

function renderProbe(swrKey: string | [string, string], fetcher: () => Promise<string>) {
  return render(
    <SWRConfig
      value={{ provider: () => new Map(), use: [persistMiddleware], shouldRetryOnError: false }}
    >
      <Probe swrKey={swrKey} fetcher={fetcher} />
    </SWRConfig>
  )
}

const networkError = () =>
  new ConnectError(
    'Failed to fetch',
    Code.Unknown,
    undefined,
    undefined,
    new TypeError('Failed to fetch')
  )

describe('persistMiddleware', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    markLive()
  })

  it('saves successful responses under the serialized key', async () => {
    renderProbe(['/feeds', 'x'], () => Promise.resolve('live'))

    expect(await screen.findByText('live')).toBeInTheDocument()
    expect(mockSave).toHaveBeenCalledWith(unstable_serialize(['/feeds', 'x']), 'live')
  })

  it('serves the saved copy on a network error', async () => {
    mockLoad.mockResolvedValue({ data: 'saved', savedAt: 42 })
    renderProbe('/recipes', () => Promise.reject(networkError()))

    expect(await screen.findByText('saved')).toBeInTheDocument()
    expect(mockLoad).toHaveBeenCalledWith(unstable_serialize('/recipes'))
    expect(getSnapshot().servedFromCacheAt).toBe(42)
  })

  it('tracks per key whether the last response was the saved copy', async () => {
    mockLoad.mockResolvedValue({ data: 'saved', savedAt: 42 })
    renderProbe(['/shoppinglist', 'a'], () => Promise.reject(networkError()))
    expect(await screen.findByText('saved')).toBeInTheDocument()
    expect(servedFromCache(['/shoppinglist', 'a'])).toBe(true)
    expect(servedFromCache('/never-fetched')).toBe(false)

    renderProbe(['/shoppinglist', 'a'], () => Promise.resolve('live'))
    expect(await screen.findByText('live')).toBeInTheDocument()
    expect(servedFromCache(['/shoppinglist', 'a'])).toBe(false)
  })

  it('surfaces the network error when nothing was saved', async () => {
    mockLoad.mockResolvedValue(undefined)
    renderProbe('/recipes', () => Promise.reject(networkError()))

    expect(await screen.findByText('error:[unknown] Failed to fetch')).toBeInTheDocument()
  })

  it('surfaces server errors without consulting the store', async () => {
    renderProbe('/recipes', () => Promise.reject(new ConnectError('nope', Code.PermissionDenied)))

    expect(await screen.findByText('error:[permission_denied] nope')).toBeInTheDocument()
    expect(mockLoad).not.toHaveBeenCalled()
  })

  it('re-applies queued writes to fetched and saved data', async () => {
    vi.mocked(applyPending).mockImplementation(async (_key, data) => `${String(data)}+pending`)
    renderProbe('/recipes', () => Promise.resolve('live'))

    expect(await screen.findByText('live+pending')).toBeInTheDocument()
    expect(applyPending).toHaveBeenCalledWith('/recipes', 'live')
    expect(mockSave).toHaveBeenCalledWith(unstable_serialize('/recipes'), 'live')
    vi.mocked(applyPending).mockImplementation(async (_key, data) => data)
  })

  it('neither saves nor falls back for excluded keys', async () => {
    renderProbe('/taste/shows/search', () => Promise.resolve('live'))
    expect(await screen.findByText('live')).toBeInTheDocument()

    renderProbe('/release', () => Promise.reject(networkError()))
    await waitFor(() => expect(screen.getByText(/error:/)).toBeInTheDocument())

    expect(mockSave).not.toHaveBeenCalled()
    expect(mockLoad).not.toHaveBeenCalled()
  })
})
