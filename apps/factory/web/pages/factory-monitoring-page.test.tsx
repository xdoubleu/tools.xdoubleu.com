import { render, screen } from '@testing-library/react'

vi.mock('../components/MonitoringClient', () => ({
  __esModule: true,
  default: () => <div data-testid="monitoring" />
}))

import FactoryMonitoringPage from './monitoring/page'

describe('FactoryMonitoringPage', () => {
  it('renders the monitoring page', () => {
    render(<FactoryMonitoringPage />)
    expect(screen.getByTestId('monitoring')).toBeInTheDocument()
  })
})
