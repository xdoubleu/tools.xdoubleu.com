import { render, screen } from '@testing-library/react'

vi.mock('@/components/connections/ConnectionsClient', () => ({
  __esModule: true,
  default: () => <div data-testid="connections" />
}))

import ConnectionsPage from '@/app/connections/page'

describe('ConnectionsPage', () => {
  it('renders the connections', () => {
    render(<ConnectionsPage />)
    expect(screen.getByTestId('connections')).toBeInTheDocument()
  })
})
