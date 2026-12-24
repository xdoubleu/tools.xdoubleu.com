import { render, screen } from '@testing-library/react'

vi.mock('../components/RoutinesClient', () => ({
  __esModule: true,
  default: () => <div data-testid="routines" />
}))

import FactoryRoutinesPage from './routines/page'

describe('FactoryRoutinesPage', () => {
  it('renders the routines', () => {
    render(<FactoryRoutinesPage />)
    expect(screen.getByTestId('routines')).toBeInTheDocument()
  })
})
