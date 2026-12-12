import { render, screen } from '@testing-library/react'

const mockUse = vi.fn()
vi.mock('@/hooks/useFactory', () => ({ useFactoryMonitoring: () => mockUse() }))
vi.mock('@/components/AppSections', () => ({ __esModule: true, default: () => null }))

import MonitoringClient from '@/components/factory/MonitoringClient'

const issue = (title: string, link: string, severity = 'critical') => ({
  title,
  link,
  severity,
  since: ''
})

describe('MonitoringClient', () => {
  it('shows each source with its issues, an error, or nothing open', () => {
    mockUse.mockReturnValue({
      data: {
        count: 2,
        sections: [
          {
            name: 'Factory',
            error: '',
            issues: [
              issue('Task job T-1 failed', '/factory'),
              issue('Bad', 'https://x.test/1', 'warning')
            ]
          },
          { name: 'Sentry', error: 'Sentry is not connected', issues: [] },
          { name: 'GitHub', error: '', issues: [] }
        ]
      }
    })
    render(<MonitoringClient />)
    expect(screen.getByText('Monitoring · 2 open')).toBeInTheDocument()
    expect(screen.getByText('Task job T-1 failed').closest('a')).toBeNull()
    expect(screen.getByRole('link', { name: 'Bad' })).toHaveAttribute('href', 'https://x.test/1')
    expect(screen.getByText('Sentry is not connected')).toBeInTheDocument()
    expect(screen.getByText('Nothing open.')).toBeInTheDocument()
  })

  it('shows loading and error states', () => {
    mockUse.mockReturnValue({ data: undefined, error: undefined, isLoading: true })
    const { rerender } = render(<MonitoringClient />)
    expect(screen.getByText(/loading monitoring/i)).toBeInTheDocument()
    mockUse.mockReturnValue({ data: undefined, error: new Error('x'), isLoading: false })
    rerender(<MonitoringClient />)
    expect(screen.getByText(/failed to load/i)).toBeInTheDocument()
  })
})
