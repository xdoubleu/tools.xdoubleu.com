import { renderHook } from '@testing-library/react'

const mockMutate = vi.fn()
const mockUseSWR = vi.fn()
vi.mock('swr', () => ({
  __esModule: true,
  default: (...args: unknown[]) => mockUseSWR(...args),
  useSWRConfig: () => ({ mutate: mockMutate })
}))
const mockClient = {
  listBacklogVerdicts: vi.fn().mockResolvedValue({ verdicts: [] }),
  keepBacklogItem: vi.fn().mockResolvedValue({})
}
vi.mock('@/lib/client', () => ({ createServiceClient: vi.fn(() => mockClient) }))
vi.mock('@/lib/gen/taste/v1/taste_pb', () => ({ TasteService: {} }))

import { useBacklogVerdicts, useKeepBacklogItem } from '@/hooks/useTasteBacklog'

describe('useTasteBacklog', () => {
  it('reads the personal or shared list', async () => {
    renderHook(() => useBacklogVerdicts(true))
    const [key, fetcher] = mockUseSWR.mock.calls[0]
    expect(key).toBe('/taste/backlog/shared')
    await fetcher()
    expect(mockClient.listBacklogVerdicts).toHaveBeenCalledWith({ shared: true })
  })

  it('keeps then drops the item from the cached list', async () => {
    const { result } = renderHook(() => useKeepBacklogItem(false))
    await result.current('books', '2')
    expect(mockClient.keepBacklogItem).toHaveBeenCalledWith({ app: 'books', itemId: '2' })
    const [key, update] = mockMutate.mock.calls[0]
    expect(key).toBe('/taste/backlog')
    const next = update({
      verdicts: [
        { app: 'books', itemId: '2' },
        { app: 'books', itemId: '3' }
      ]
    })
    expect(next.verdicts).toEqual([{ app: 'books', itemId: '3' }])
    expect(update(undefined)).toBeUndefined()
  })
})
