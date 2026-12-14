import { render, screen } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import GamesSeries from '@/components/games/GamesSeries'
import { GameSchema, SeriesGameSchema, SeriesSchema } from '@/lib/gen/games/v1/games_pb'

const series = create(SeriesSchema, {
  qid: 'Q1',
  name: 'Test Saga',
  playedCount: 1,
  completedCount: 0,
  completionRate: '25.00',
  games: [
    create(SeriesGameSchema, {
      position: '1',
      played: true,
      game: create(GameSchema, { id: 7, name: 'First', completionRate: '50.00' })
    }),
    create(SeriesGameSchema, {
      position: '2',
      played: false,
      game: create(GameSchema, { id: 8, name: 'Second', completionRate: '0.00' })
    })
  ]
})

describe('GamesSeries', () => {
  it('shows progress and games in order with played state', () => {
    render(<GamesSeries series={[series]} hrefFor={(g) => `/games/${g.id}`} />)
    expect(screen.getByText('Test Saga')).toBeInTheDocument()
    expect(screen.getByText(/1 of 2 played/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'First' })).toHaveAttribute('href', '/games/7')
    expect(screen.getByRole('link', { name: 'Second' })).toHaveAttribute('href', '/games/8')
    expect(screen.getByText('Unplayed')).toBeInTheDocument()
  })

  it('shows an empty state without series', () => {
    render(<GamesSeries series={[]} hrefFor={() => ''} />)
    expect(screen.getByText('No series yet.')).toBeInTheDocument()
  })
})
