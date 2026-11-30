import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { usePathname } from '@/hooks/navigation'
import BreadcrumbRecorder from '@/components/report/BreadcrumbRecorder'
import { breadcrumbTrail, clearBreadcrumbs } from '@/lib/report/breadcrumbs'

beforeEach(clearBreadcrumbs)

it('records the route and clicks, and stops listening on unmount', () => {
  vi.mocked(usePathname).mockReturnValue('/feeds')
  const { unmount } = render(
    <MemoryRouter initialEntries={['/feeds']}>
      <BreadcrumbRecorder />
      <button>Refresh</button>
    </MemoryRouter>
  )
  fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
  expect(breadcrumbTrail()).toEqual(['route /feeds', 'click Refresh'])
  unmount()
  fireEvent.click(document.body)
  expect(breadcrumbTrail()).toHaveLength(2)
})
