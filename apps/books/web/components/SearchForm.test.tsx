import { act, fireEvent, render, screen } from '@testing-library/react'
import { SearchForm } from './SearchForm'

const navigate = vi.hoisted(() => vi.fn())
vi.mock('react-router', () => ({ useNavigate: () => navigate }))

beforeEach(() => {
  vi.useFakeTimers()
  navigate.mockReset()
})

afterEach(() => vi.useRealTimers())

const advance = (ms: number) => act(() => vi.advanceTimersByTime(ms))

describe('SearchForm', () => {
  it('searches while someone types, after a short pause', () => {
    render(<SearchForm action="/library" label="Search books" />)
    const input = screen.getByRole('searchbox', { name: 'Search books' })
    fireEvent.change(input, { target: { value: 'dune' } })
    advance(299)
    expect(navigate).not.toHaveBeenCalled()
    advance(1)
    expect(navigate).toHaveBeenCalledWith('/library?q=dune', {
      replace: true,
      preventScrollReset: true
    })
  })

  it('clears the search and searches on Enter', () => {
    const { rerender } = render(<SearchForm action="/library" label="Search books" query="dune" />)
    const input = screen.getByRole('searchbox', { name: 'Search books' })
    expect(input).toHaveValue('dune')
    advance(300)
    expect(navigate).not.toHaveBeenCalled()
    fireEvent.change(input, { target: { value: '' } })
    advance(300)
    expect(navigate).toHaveBeenCalledWith('/library', {
      replace: true,
      preventScrollReset: true
    })
    navigate.mockReset()
    rerender(<SearchForm action="/add" label="Title, author or ISBN" />)
    const addInput = screen.getByRole('searchbox', { name: 'Title, author or ISBN' })
    fireEvent.change(addInput, { target: { value: 'tehanu' } })
    fireEvent.submit(addInput.closest('form')!)
    expect(navigate).toHaveBeenCalledWith('/add?q=tehanu', { preventScrollReset: true })
  })

  it('keeps a plain form for a page without a script', () => {
    render(<SearchForm action="/add" label="Title, author or ISBN" autoFocus />)
    const input = screen.getByRole('searchbox', { name: 'Title, author or ISBN' })
    expect(input).toHaveAttribute('name', 'q')
    expect(input.closest('form')).toHaveAttribute('action', '/add')
    expect(input).toHaveFocus()
  })
})
