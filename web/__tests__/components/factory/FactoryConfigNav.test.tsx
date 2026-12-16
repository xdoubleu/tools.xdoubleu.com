import { fireEvent, render, screen } from '@testing-library/react'
import FactoryConfigNav from '@/components/factory/FactoryConfigNav'
import AppSections from '@/components/AppSections'
import { usePathname, useRouter } from '@/hooks/navigation'

describe('FactoryConfigNav', () => {
  it('marks the current config page and switches on tap', () => {
    vi.mocked(usePathname).mockReturnValue('/factory/routines')
    const push = vi.fn()
    vi.mocked(useRouter).mockReturnValue({ push, replace: vi.fn(), back: vi.fn() })
    render(<FactoryConfigNav />)
    expect(screen.getByRole('tab', { name: 'Routines' })).toHaveAttribute('aria-selected', 'true')
    fireEvent.click(screen.getByRole('tab', { name: 'Routines' }))
    expect(push).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('tab', { name: 'Repos' }))
    expect(push).toHaveBeenCalledWith('/factory/repos')
  })

  it('keeps the Config tab selected on every config page', () => {
    vi.mocked(usePathname).mockReturnValue('/factory/repos')
    render(<AppSections app="factory" />)
    expect(screen.getByRole('tab', { name: 'Config' })).toHaveAttribute('aria-selected', 'true')
  })
})
