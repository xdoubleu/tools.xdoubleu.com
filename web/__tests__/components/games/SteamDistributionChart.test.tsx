import type React from 'react'
import { Children, cloneElement, isValidElement } from 'react'
import { render, screen, fireEvent } from '@testing-library/react'
import SteamDistributionChart from '@/components/games/SteamDistributionChart'

type BarProps = { onClick?: (entry: unknown) => void; data?: unknown[] }

type BarChartProps = { children: React.ReactNode; data: unknown[] }

type MapIsValidElementValue = { data?: unknown[] }

type ResponsiveContainerProps = { children: React.ReactNode }

// Renders one clickable element per data entry to exercise onBucketClick.
vi.mock('recharts', () => {
  const Bar = ({ onClick, data }: BarProps) => (
    <>
      {(data ?? []).map((entry, i) => (
        <button key={i} data-testid={`bar-${i}`} onClick={() => onClick?.(entry)} />
      ))}
    </>
  )
  return {
    BarChart: ({ children, data }: BarChartProps) => (
      <div data-testid="bar-chart">
        {Children.map(children, (child) =>
          isValidElement<MapIsValidElementValue>(child) && child.type === Bar
            ? cloneElement(child, { data })
            : child
        )}
      </div>
    ),
    Bar,
    XAxis: () => null,
    YAxis: () => null,
    CartesianGrid: () => null,
    Tooltip: () => null,
    Cell: () => null,
    ResponsiveContainer: ({ children }: ResponsiveContainerProps) => (
      <div data-testid="responsive-container">{children}</div>
    )
  }
})

describe('SteamDistributionChart', () => {
  it('renders empty state when distribution is empty', () => {
    render(<SteamDistributionChart distribution={[]} />)
    expect(screen.getByText('No distribution data available.')).toBeInTheDocument()
  })

  it('renders chart when distribution has data', () => {
    const distribution = [5, 10, 8, 3, 2, 1, 4, 6, 7, 9, 11]
    render(<SteamDistributionChart distribution={distribution} />)
    expect(screen.getByTestId('bar-chart')).toBeInTheDocument()
  })

  it('calls onBucketClick with the bucket index when a bar is clicked', () => {
    const distribution = [5, 10, 8, 3, 2, 1, 4, 6, 7, 9, 11]
    const onBucketClick = vi.fn()
    render(<SteamDistributionChart distribution={distribution} onBucketClick={onBucketClick} />)

    fireEvent.click(screen.getByTestId('bar-1'))
    expect(onBucketClick).toHaveBeenCalledWith(1)

    fireEvent.click(screen.getByTestId('bar-10'))
    expect(onBucketClick).toHaveBeenCalledWith(10)
  })
})
