const mockReplace = vi.fn()
let mockListParam = ''
vi.mock('@/hooks/navigation', () => ({
  useRouter: () => ({ replace: mockReplace }),
  usePathname: () => '/movies',
  useSearchParams: () => new URLSearchParams(mockListParam)
}))

import { fireEvent, render, screen } from '@testing-library/react'
import ListSwitch from '@/components/ListSwitch'

describe('ListSwitch', () => {
  beforeEach(() => {
    mockReplace.mockClear()
    mockListParam = ''
  })

  it('switches to the family list', () => {
    render(<ListSwitch />)
    fireEvent.click(screen.getByRole('tab', { name: 'Family' }))
    expect(mockReplace).toHaveBeenCalledWith('/movies?list=shared')
  })

  it('switches back to the solo list', () => {
    mockListParam = 'list=shared'
    render(<ListSwitch />)
    fireEvent.click(screen.getByRole('tab', { name: 'Mine' }))
    expect(mockReplace).toHaveBeenCalledWith('/movies')
  })

  it('ignores a re-tap on the active segment', () => {
    render(<ListSwitch />)
    fireEvent.click(screen.getByRole('tab', { name: 'Mine' }))
    expect(mockReplace).not.toHaveBeenCalled()
  })
})
