import { render, screen } from '@testing-library/react'

vi.mock('../components/ConnectionsClient', () => ({
  __esModule: true,
  default: () => <div data-testid="connections" />
}))

import FactoryConnectionsPage from './connections/page'

describe('FactoryConnectionsPage', () => {
  it('renders the connections', () => {
    render(<FactoryConnectionsPage />)
    expect(screen.getByTestId('connections')).toBeInTheDocument()
  })
})
