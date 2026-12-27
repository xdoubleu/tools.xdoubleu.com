import { render, renderHook, screen } from '@testing-library/react'
import useSWR from 'swr'
import { persistMiddleware } from '@/lib/offline/persist'
import SWRProvider, { useSessionEffects } from '@/components/SWRProvider'
import { startAnalytics } from '@/lib/analytics'
import { claimOfflineData } from '@/lib/offline/session'

vi.mock('@/lib/offline/session', () => ({
  claimOfflineData: vi.fn(async () => {})
}))

vi.mock('@/lib/offline/persist', () => ({
  persistMiddleware: vi.fn((useSWRNext: unknown) => useSWRNext)
}))

vi.mock('@/lib/analytics', () => ({ startAnalytics: vi.fn() }))

describe('SWRProvider', () => {
  it('saves responses for offline use', () => {
    function Probe() {
      const { data } = useSWR('/probe', () => 'live')
      return <span>{data ?? 'loading'}</span>
    }

    render(
      <SWRProvider>
        <Probe />
      </SWRProvider>
    )

    expect(screen.getByText('loading')).toBeInTheDocument()
    expect(persistMiddleware).toHaveBeenCalled()
  })
})

describe('useSessionEffects', () => {
  beforeEach(() => vi.clearAllMocks())

  it('starts analytics and claims the offline data for who is signed in', () => {
    const { rerender } = renderHook(({ id }) => useSessionEffects(id), {
      initialProps: { id: 'user-a' }
    })
    expect(startAnalytics).toHaveBeenCalledWith('user-a')
    expect(claimOfflineData).toHaveBeenCalledWith('user-a')

    rerender({ id: 'user-b' })
    expect(startAnalytics).toHaveBeenCalledWith('user-b')
  })

  it('records nobody who is not signed in', () => {
    renderHook(() => useSessionEffects(undefined))

    expect(startAnalytics).not.toHaveBeenCalled()
    expect(claimOfflineData).not.toHaveBeenCalled()
  })
})
