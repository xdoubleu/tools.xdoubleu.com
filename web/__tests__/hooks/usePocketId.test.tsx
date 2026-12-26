import type { PropsWithChildren } from 'react'
import { renderHook, waitFor } from '@testing-library/react'
import { SWRConfig } from 'swr'

const client = vi.hoisted(() => ({
  getPocketIDLink: vi.fn(),
  beginPocketIDLink: vi.fn(),
  unlinkPocketID: vi.fn()
}))
vi.mock('@/lib/client', () => ({ createServiceClient: () => client }))

import { useBeginPocketIdLink, usePocketIdLink, useUnlinkPocketId } from '@/hooks/usePocketId'

const freshCache = ({ children }: PropsWithChildren) => (
  <SWRConfig value={{ provider: () => new Map() }}>{children}</SWRConfig>
)

describe('usePocketId', () => {
  it('reads which account is linked', async () => {
    client.getPocketIDLink.mockResolvedValue({ linked: true, username: 'someone' })
    const { result } = renderHook(() => usePocketIdLink(), { wrapper: freshCache })
    await waitFor(() => expect(result.current.data).toEqual({ linked: true, username: 'someone' }))
  })

  it('returns where to go to link', async () => {
    client.beginPocketIDLink.mockResolvedValue({ url: 'https://id.example/authorize' })
    const { result } = renderHook(() => useBeginPocketIdLink())
    await expect(result.current()).resolves.toBe('https://id.example/authorize')
  })

  it('removes the link', async () => {
    client.unlinkPocketID.mockResolvedValue({})
    const { result } = renderHook(() => useUnlinkPocketId())
    await result.current()
    expect(client.unlinkPocketID).toHaveBeenCalledWith({})
  })
})
