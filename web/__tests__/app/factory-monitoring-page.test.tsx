import { render, screen } from '@testing-library/react'

vi.mock('@/components/factory/MonitoringClient', () => ({
  __esModule: true,
  default: () => <div data-testid="monitoring" />
}))

import FactoryMonitoringPage from '@/app/factory/monitoring/page'

describe('FactoryMonitoringPage', () => {
  it('renders the monitoring page', () => {
    render(<FactoryMonitoringPage />)
    expect(screen.getByTestId('monitoring')).toBeInTheDocument()
  })
})
