import { fireEvent, render, screen } from '@testing-library/react'
import { FinishesChart } from './FinishesChart'

const points = [
  { day: '2029-02-03', total: 1 },
  { day: '2029-05-01', total: 2 }
]

const chart = () => <FinishesChart points={points} from="2029-01-01" to="2029-06-15" />

describe('FinishesChart', () => {
  it('draws grid lines and date ticks', () => {
    const { container } = render(chart())
    expect(container.querySelectorAll('[data-chart-grid] line')).toHaveLength(5)
    const dates = container.querySelector('[data-chart-dates]')
    expect(dates).toHaveTextContent('01/01/2029')
    expect(dates).toHaveTextContent('25/02/2029')
    expect(dates).toHaveTextContent('21/04/2029')
    expect(dates).toHaveTextContent('15/06/2029')
  })

  it.each([
    ['2029-06-15', '2029-06-15', 1],
    ['2029-06-01', '2029-06-11', 2],
    ['2029-05-01', '2029-06-15', 3],
    ['2029-01-01', '2029-06-15', 4]
  ])('spaces dates for a %s to %s range', (from, to, count) => {
    const { container } = render(
      <FinishesChart points={[{ day: to, total: 1 }]} from={from} to={to} />
    )
    expect(container.querySelectorAll('[data-chart-dates] span')).toHaveLength(count)
  })

  it('shows a tooltip for a point on hover, focus and tap', () => {
    render(chart())
    const point = screen.getByRole('img', { name: '1 book finished by 03/02/2029' })
    expect(screen.queryByRole('status')).not.toBeInTheDocument()

    fireEvent.mouseEnter(point)
    expect(screen.getByRole('status')).toHaveTextContent('1 book finished by 03/02/2029')

    fireEvent.mouseLeave(point)
    expect(screen.queryByRole('status')).not.toBeInTheDocument()

    fireEvent.focus(point)
    expect(screen.getByRole('status')).toHaveTextContent('1 book finished by 03/02/2029')
    fireEvent.blur(point)
    expect(screen.queryByRole('status')).not.toBeInTheDocument()

    fireEvent.click(point)
    expect(screen.getByRole('status')).toHaveTextContent('1 book finished by 03/02/2029')
  })
})
