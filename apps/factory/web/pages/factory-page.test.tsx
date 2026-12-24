import { render, screen } from '@testing-library/react'

vi.mock('../components/FactoryClient', () => ({
  __esModule: true,
  default: () => <div data-testid="board" />
}))

import FactoryPage from './page'

describe('FactoryPage', () => {
  it('renders the board', () => {
    render(<FactoryPage />)
    expect(screen.getByTestId('board')).toBeInTheDocument()
  })
})
