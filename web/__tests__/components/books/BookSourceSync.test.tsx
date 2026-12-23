import type { Mock } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import BookSourceSync from '@/components/books/BookSourceSync'

const mockApplyBookSource = vi.fn()

type MockSourcesResponse = { proposal: unknown }

type MockSourcesData = {
  data: MockSourcesResponse | undefined
  isLoading: boolean
  error: Error | undefined
}
const mockSourcesData: MockSourcesData = {
  data: undefined,
  isLoading: false,
  error: undefined
}
const mockMutate = vi.fn()

const mockUseBookSources: Mock<(...args: unknown[]) => typeof mockSourcesData> = vi.fn(
  () => mockSourcesData
)

vi.mock('@/hooks/useBooks', () => ({
  useBookSources: (...args: unknown[]) => mockUseBookSources(...args),
  useApplyBookSource: () => mockApplyBookSource
}))

vi.mock('swr', () => ({
  mutate: (...args: unknown[]) => mockMutate(...args)
}))

beforeEach(() => {
  mockApplyBookSource.mockReset().mockResolvedValue({})
  mockUseBookSources.mockClear()
  mockMutate.mockReset()
  mockSourcesData.data = undefined
  mockSourcesData.isLoading = false
  mockSourcesData.error = undefined
})

describe('BookSourceSync', () => {
  it('shows a button and does not fetch until clicked', () => {
    render(<BookSourceSync bookId="b1" />)
    expect(screen.getByRole('button', { name: /sync metadata source/i })).toBeInTheDocument()
    expect(screen.queryByText(/loading sources/i)).not.toBeInTheDocument()
  })

  it('shows a loading state after the button is clicked', () => {
    mockSourcesData.isLoading = true
    render(<BookSourceSync bookId="b1" />)
    fireEvent.click(screen.getByRole('button', { name: /sync metadata source/i }))
    expect(screen.getByText(/loading sources/i)).toBeInTheDocument()
  })

  it('shows an error state when the fetch fails', () => {
    mockSourcesData.error = new Error('boom')
    render(<BookSourceSync bookId="b1" />)
    fireEvent.click(screen.getByRole('button', { name: /sync metadata source/i }))
    expect(screen.getByText(/failed to fetch sources/i)).toBeInTheDocument()
  })

  it('renders the fetched proposal and applies the chosen source', async () => {
    mockSourcesData.data = {
      proposal: {
        bookId: 'b1',
        library: {
          source: '',
          title: 'Dune',
          authors: [],
          coverUrl: '',
          description: '',
          pageCount: 0,
          isbn13: '',
          differs: []
        },
        sources: [
          {
            source: 'unicat',
            title: 'Dune (UC)',
            authors: ['Frank Herbert'],
            coverUrl: '',
            description: '',
            pageCount: 0,
            isbn13: '',
            differs: ['authors'],
            index: 0
          }
        ]
      }
    }
    render(<BookSourceSync bookId="b1" />)
    fireEvent.click(screen.getByRole('button', { name: /sync metadata source/i }))

    fireEvent.click(screen.getByRole('radio', { name: 'UniCat' }))
    fireEvent.click(screen.getByRole('button', { name: 'Apply' }))

    await waitFor(() =>
      expect(mockApplyBookSource).toHaveBeenCalledWith('b1', 'unicat', 0, undefined)
    )
    expect(mockMutate).toHaveBeenCalledWith('/books')
  })

  it('re-fetches with tweaked search terms and applies with the override', async () => {
    mockSourcesData.data = {
      proposal: {
        bookId: 'b1',
        library: {
          source: '',
          title: 'Misspelled Titel',
          authors: ['Author'],
          coverUrl: '',
          description: '',
          pageCount: 0,
          isbn13: '',
          differs: []
        },
        sources: []
      }
    }
    render(<BookSourceSync bookId="b1" />)
    fireEvent.click(screen.getByRole('button', { name: /sync metadata source/i }))

    expect(mockUseBookSources).toHaveBeenLastCalledWith('b1', true, undefined)

    fireEvent.change(screen.getByPlaceholderText('Title'), {
      target: { value: 'Correct Title' }
    })
    fireEvent.click(screen.getByRole('button', { name: /search with these terms/i }))

    const override = { title: 'Correct Title', author: 'Author' }
    expect(mockUseBookSources).toHaveBeenLastCalledWith('b1', true, override)

    fireEvent.click(screen.getByRole('button', { name: 'Apply' }))
    await waitFor(() => expect(mockApplyBookSource).toHaveBeenCalledWith('b1', '', 0, override))
  })
})
