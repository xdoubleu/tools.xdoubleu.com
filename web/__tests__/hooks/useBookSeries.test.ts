import { renderHook } from '@testing-library/react'

vi.mock('swr', () => ({ __esModule: true, default: vi.fn() }))
const mockGetSeries = vi.fn()
const mockListSeries = vi.fn()
vi.mock('@/lib/client', () => ({
  createServiceClient: () => ({ getSeries: mockGetSeries, listSeries: mockListSeries })
}))
vi.mock('@/lib/gen/books/v1/library_pb', () => ({ LibraryService: {} }))

import useSWR from 'swr'
import { useBookSeries, useSeriesList } from '@/hooks/useBookSeries'
import { swrKeys } from '@/lib/swrKeys'

const mockUseSWR = vi.mocked(useSWR)

describe('useBookSeries', () => {
  beforeEach(() => mockUseSWR.mockReset())

  it('fetches the named series', async () => {
    renderHook(() => useBookSeries('Discworld'))
    expect(mockUseSWR.mock.calls[0]![0]).toEqual(swrKeys.bookSeries('Discworld'))
    const fetcher = mockUseSWR.mock.calls[0]![1]!
    await fetcher()
    expect(mockGetSeries).toHaveBeenCalledWith({ name: 'Discworld' })
  })

  it('skips the fetch without a name', () => {
    renderHook(() => useBookSeries(''))
    expect(mockUseSWR.mock.calls[0][0]).toBeNull()
  })
})

describe('useSeriesList', () => {
  it("lists the caller's series", async () => {
    mockUseSWR.mockReset()
    renderHook(() => useSeriesList())
    expect(mockUseSWR.mock.calls[0]![0]).toEqual(swrKeys.bookSeriesList)
    await mockUseSWR.mock.calls[0]![1]!()
    expect(mockListSeries).toHaveBeenCalledWith({})
  })
})
