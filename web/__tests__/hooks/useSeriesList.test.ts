import { renderHook } from '@testing-library/react'

const mockMutate = vi.fn()
vi.mock('swr', () => ({
  __esModule: true,
  default: vi.fn(),
  mutate: (k: unknown) => mockMutate(k)
}))
const client = {
  listSeries: vi.fn().mockResolvedValue({ series: [{ name: 'X' }] }),
  addSeries: vi.fn().mockResolvedValue({}),
  dropSeries: vi.fn().mockResolvedValue({}),
  undoDropSeries: vi.fn().mockResolvedValue({}),
  setSeriesNotASeries: vi.fn().mockResolvedValue({})
}
vi.mock('@/lib/client', () => ({ createServiceClient: () => client }))
vi.mock('@/lib/gen/books/v1/library_pb', () => ({ LibraryService: {} }))

import useSWR from 'swr'
import { useSeriesActions, useSeriesList } from '@/hooks/useSeriesList'
import { swrKeys } from '@/lib/swrKeys'

describe('useSeriesList', () => {
  it('lists the series', async () => {
    renderHook(() => useSeriesList())
    const call = vi.mocked(useSWR).mock.calls[0]!
    expect(call[0]).toBe(swrKeys.bookSeriesList)
    expect(await call[1]!()).toEqual([{ name: 'X' }])
  })

  it('runs each action then refreshes the list', async () => {
    const { result } = renderHook(() => useSeriesActions())
    await result.current.add('X')
    await result.current.drop('X')
    await result.current.undoDrop('X')
    await result.current.setNotASeries('X', true)
    expect(client.addSeries).toHaveBeenCalledWith({ name: 'X' })
    expect(client.dropSeries).toHaveBeenCalledWith({ name: 'X' })
    expect(client.undoDropSeries).toHaveBeenCalledWith({ name: 'X' })
    expect(client.setSeriesNotASeries).toHaveBeenCalledWith({ name: 'X', notASeries: true })
    expect(mockMutate).toHaveBeenCalledTimes(4)
    expect(mockMutate).toHaveBeenCalledWith(swrKeys.bookSeriesList)
  })
})
