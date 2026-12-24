import { render, screen } from '@testing-library/react'

vi.mock('../components/RunnersClient', () => ({
  __esModule: true,
  default: () => <div data-testid="runners" />
}))

import FactoryRunnersPage from './runners/page'

describe('FactoryRunnersPage', () => {
  it('renders the runners', () => {
    render(<FactoryRunnersPage />)
    expect(screen.getByTestId('runners')).toBeInTheDocument()
  })
})
