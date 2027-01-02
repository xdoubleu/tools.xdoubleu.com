import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { SuggestionsNote } from './SuggestionsNote'

beforeEach(() => {
  localStorage.clear()
})

describe('SuggestionsNote', () => {
  it('hides itself and remembers the count it hid', async () => {
    const { unmount } = render(<SuggestionsNote rules={1} drops={0} signature="r:f1:Ads" />)
    fireEvent.click(screen.getByRole('button', { name: 'Hide suggestions' }))
    expect(screen.queryByText(/suggested filter/)).toBeNull()
    expect(localStorage.getItem('feeds:suggestions-hidden')).toBe('r:f1:Ads')
    unmount()

    render(<SuggestionsNote rules={1} drops={0} signature="r:f1:Ads" />)
    await waitFor(() => expect(screen.queryByText(/suggested filter/)).toBeNull())
  })

  it('comes back when the suggestions change, and handles no storage', () => {
    localStorage.setItem('feeds:suggestions-hidden', 'r:f1:Ads')
    render(<SuggestionsNote rules={2} drops={0} signature="r:f1:Ads|r:f2:News" />)
    expect(screen.getByText(/2 suggested filters/)).toBeInTheDocument()
    vi.stubGlobal('localStorage', {
      getItem: () => {
        throw new Error('blocked')
      },
      setItem: () => {
        throw new Error('blocked')
      }
    })
    fireEvent.click(screen.getByRole('button', { name: 'Hide suggestions' }))
    expect(screen.queryByText(/suggested filters/)).toBeNull()
    vi.unstubAllGlobals()
  })
})
