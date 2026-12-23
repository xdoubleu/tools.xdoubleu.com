import { render } from '@testing-library/react'
import OfflineBooksSync from '@/components/books/OfflineBooksSync'

type LibraryStateData = { library?: object }

interface LibraryState {
  data?: LibraryStateData
  error?: Error
  isValidating: boolean
}

let mockLibrary: LibraryState = { isValidating: false }
const mockUseLibrary = vi.fn<(config: unknown) => LibraryState>(() => mockLibrary)
vi.mock('@/hooks/useBooks', () => ({
  useLibrary: (config: unknown) => mockUseLibrary(config)
}))

let mockServedFromCache = false
const mockServedFromCacheFn = vi.fn<(key: unknown) => boolean>(() => mockServedFromCache)
vi.mock('@/lib/offline/persist', () => ({
  servedFromCache: (key: unknown) => mockServedFromCacheFn(key)
}))

const mockSync = vi.fn()
vi.mock('@/lib/books/offlineSync', () => ({
  syncOfflineBooks: (library: unknown) => mockSync(library)
}))

const library = { reading: [] }

beforeEach(() => {
  vi.clearAllMocks()
  mockServedFromCache = false
  mockSync.mockResolvedValue(undefined)
})

describe('OfflineBooksSync', () => {
  it('syncs once the library finishes loading live', () => {
    mockLibrary = { isValidating: true }
    const { rerender } = render(<OfflineBooksSync />)
    expect(mockSync).not.toHaveBeenCalled()

    mockLibrary = { data: { library }, isValidating: false }
    rerender(<OfflineBooksSync />)
    expect(mockSync).toHaveBeenCalledWith(library)
  })

  it('syncs again after each refresh', () => {
    mockLibrary = { data: { library }, isValidating: false }
    const { rerender } = render(<OfflineBooksSync />)
    mockLibrary = { data: { library }, isValidating: true }
    rerender(<OfflineBooksSync />)
    mockLibrary = { data: { library }, isValidating: false }
    rerender(<OfflineBooksSync />)
    expect(mockSync).toHaveBeenCalledTimes(2)
  })

  it('waits for a revalidation to finish before trusting the data', () => {
    mockLibrary = { data: { library }, isValidating: true }
    render(<OfflineBooksSync />)
    expect(mockSync).not.toHaveBeenCalled()
  })

  it('does nothing when the library failed to load', () => {
    mockLibrary = { data: { library }, error: new Error('boom'), isValidating: false }
    render(<OfflineBooksSync />)
    expect(mockSync).not.toHaveBeenCalled()
  })

  it('does nothing without library data', () => {
    mockLibrary = { data: {}, isValidating: false }
    render(<OfflineBooksSync />)
    expect(mockSync).not.toHaveBeenCalled()
  })

  it('does nothing with the saved library served in place of live data', () => {
    mockServedFromCache = true
    mockLibrary = { data: { library }, isValidating: false }
    render(<OfflineBooksSync />)
    expect(mockServedFromCacheFn).toHaveBeenCalledWith('/books')
    expect(mockSync).not.toHaveBeenCalled()
  })

  it('does not refetch the library on focus outside the books pages', () => {
    mockLibrary = { isValidating: true }
    render(<OfflineBooksSync />)
    expect(mockUseLibrary).toHaveBeenCalledWith({ revalidateOnFocus: false })
  })
})
