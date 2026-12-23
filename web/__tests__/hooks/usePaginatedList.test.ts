import { renderHook, act } from '@testing-library/react'
import { usePaginatedList } from '@/hooks/usePaginatedList'

type UsePaginatedListInitial = { items: number[]; hasMore: boolean }

type UsePaginatedListOptions = { initial: UsePaginatedListInitial }

type UsePaginatedListInitialItem = { id: string }

type PagedItems = { items: UsePaginatedListInitialItem[]; hasMore: boolean }

type PagedItemsOptions = { initial: PagedItems }

describe('usePaginatedList', () => {
  it('starts with the initial page', () => {
    // Stable across re-renders, as the hook requires.
    const initial = { items: [1, 2], hasMore: true }
    const { result } = renderHook(() => usePaginatedList(initial, vi.fn()))
    expect(result.current.items).toEqual([1, 2])
    expect(result.current.hasMore).toBe(true)
  })

  it('appends the next page and updates hasMore on loadMore', async () => {
    const fetchPage = vi.fn().mockResolvedValue({ items: [3], hasMore: false })
    const initial = { items: [1, 2], hasMore: true }
    const { result } = renderHook(() => usePaginatedList(initial, fetchPage))

    await act(async () => {
      await result.current.loadMore()
    })

    expect(fetchPage).toHaveBeenCalledWith(2)
    expect(result.current.items).toEqual([1, 2, 3])
    expect(result.current.hasMore).toBe(false)
  })

  it('resets to a new initial page when it changes', () => {
    const { result, rerender } = renderHook(
      ({ initial }: UsePaginatedListOptions) => usePaginatedList(initial, vi.fn()),
      { initialProps: { initial: { items: [1], hasMore: true } } }
    )
    expect(result.current.items).toEqual([1])

    rerender({ initial: { items: [9], hasMore: false } })
    expect(result.current.items).toEqual([9])
    expect(result.current.hasMore).toBe(false)
  })

  it('merges a revalidated first page instead of dropping loaded pages, when the leading items still match', async () => {
    // Revalidation returns fresh objects for the same items.
    const fetchPage = vi.fn().mockResolvedValue({ items: [{ id: '3' }], hasMore: false })
    const { result, rerender } = renderHook(
      ({ initial }: PagedItemsOptions) =>
        usePaginatedList(initial, fetchPage, (a, b) => a.id === b.id),
      { initialProps: { initial: { items: [{ id: '1' }, { id: '2' }], hasMore: true } } }
    )

    await act(async () => {
      await result.current.loadMore()
    })
    expect(result.current.items).toEqual([{ id: '1' }, { id: '2' }, { id: '3' }])

    // Same leading items: the loaded third page must survive.
    rerender({ initial: { items: [{ id: '1' }, { id: '2' }], hasMore: true } })
    expect(result.current.items).toEqual([{ id: '1' }, { id: '2' }, { id: '3' }])
  })

  it('still fully resets when the revalidated leading items genuinely differ', async () => {
    const fetchPage = vi.fn().mockResolvedValue({ items: [{ id: '3' }], hasMore: false })
    const { result, rerender } = renderHook(
      ({ initial }: PagedItemsOptions) =>
        usePaginatedList(initial, fetchPage, (a, b) => a.id === b.id),
      { initialProps: { initial: { items: [{ id: '1' }, { id: '2' }], hasMore: true } } }
    )

    await act(async () => {
      await result.current.loadMore()
    })
    expect(result.current.items).toEqual([{ id: '1' }, { id: '2' }, { id: '3' }])

    // e.g. item "1" was marked read and dropped out of an unread-only list.
    rerender({ initial: { items: [{ id: '2' }], hasMore: false } })
    expect(result.current.items).toEqual([{ id: '2' }])
    expect(result.current.hasMore).toBe(false)
  })

  it('resets to empty when the revalidated first page has no items (#913)', () => {
    const fetchPage = vi.fn()
    const { result, rerender } = renderHook(
      ({ initial }: PagedItemsOptions) =>
        usePaginatedList(initial, fetchPage, (a, b) => a.id === b.id),
      { initialProps: { initial: { items: [{ id: '1' }], hasMore: false } } }
    )

    rerender({ initial: { items: [], hasMore: false } })
    expect(result.current.items).toEqual([])
  })
})
