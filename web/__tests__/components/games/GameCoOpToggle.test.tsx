import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { create } from '@bufbuild/protobuf'
import { GameSchema } from '@/lib/gen/games/v1/games_pb'
import { isGamesLibraryKey } from '@/lib/swrKeys'

const mockSetGameCoOp = vi.fn()
const mockMutate = vi.fn()

vi.mock('swr', async () => ({
  ...(await vi.importActual('swr')),
  mutate: (...args: unknown[]) => mockMutate(...args)
}))

vi.mock('@/hooks/useGames', () => ({
  useSetGameCoOp: () => mockSetGameCoOp
}))

import GameCoOpToggle from '@/components/games/GameCoOpToggle'

function makeGame(coOp = false) {
  return create(GameSchema, {
    id: 42,
    name: 'Test Game',
    coOp
  })
}

describe('GameCoOpToggle', () => {
  beforeEach(() => {
    mockSetGameCoOp.mockReset()
    mockMutate.mockReset()
    mockSetGameCoOp.mockResolvedValue({})
  })

  it('is not pressed when not co-op', () => {
    render(<GameCoOpToggle game={makeGame()} />)
    expect(screen.getByRole('button')).toHaveAttribute('aria-pressed', 'false')
  })

  it('is pressed when already co-op', () => {
    render(<GameCoOpToggle game={makeGame(true)} />)
    expect(screen.getByRole('button')).toHaveAttribute('aria-pressed', 'true')
  })

  it('calls SetGameCoOp with true when toggled on', async () => {
    render(<GameCoOpToggle game={makeGame()} />)

    fireEvent.click(screen.getByRole('button'))

    await waitFor(() => {
      expect(mockSetGameCoOp).toHaveBeenCalledWith(42, true)
    })
    expect(mockMutate).toHaveBeenCalledWith('/games/42')
    expect(mockMutate).toHaveBeenCalledWith(isGamesLibraryKey)
  })

  it('calls SetGameCoOp with false when toggled off', async () => {
    render(<GameCoOpToggle game={makeGame(true)} />)

    fireEvent.click(screen.getByRole('button'))

    await waitFor(() => {
      expect(mockSetGameCoOp).toHaveBeenCalledWith(42, false)
    })
  })

  it('reverts to previous state on error', async () => {
    mockSetGameCoOp.mockRejectedValue(new Error('fail'))
    render(<GameCoOpToggle game={makeGame()} />)

    expect(screen.getByRole('button')).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(screen.getByRole('button'))

    await waitFor(() => {
      expect(screen.getByRole('button')).toHaveAttribute('aria-pressed', 'false')
    })
  })
})
