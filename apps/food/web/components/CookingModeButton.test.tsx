import { act, fireEvent, render, screen } from '@testing-library/react'
import { CookingModeButton } from './CookingModeButton'

const release = vi.fn()
const request = vi.fn()

beforeEach(() => {
  release.mockReset()
  request.mockReset().mockResolvedValue({ release })
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('CookingModeButton', () => {
  it('stays hidden where the screen can not be kept on', () => {
    vi.stubGlobal('navigator', {})
    const { container } = render(<CookingModeButton />)
    expect(container.querySelector('#cooking-mode')).toHaveAttribute('hidden')
  })

  it('keeps the screen on, also after coming back, until it is turned off', async () => {
    vi.stubGlobal('navigator', { wakeLock: { request } })
    render(<CookingModeButton />)
    const button = screen.getByRole('button', { name: 'Keep screen on' })
    expect(button).not.toHaveAttribute('hidden')
    fireEvent.click(button)
    await act(async () => Promise.resolve())
    expect(button).toHaveAttribute('aria-pressed', 'true')
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'))
    })
    expect(request).toHaveBeenCalledTimes(2)

    fireEvent.click(button)
    expect(release).toHaveBeenCalledOnce()
    expect(button).toHaveAttribute('aria-pressed', 'false')
    document.dispatchEvent(new Event('visibilitychange'))
    expect(request).toHaveBeenCalledTimes(2)
  })

  it('lets go when it was turned off meanwhile, and shows a refusal', async () => {
    vi.stubGlobal('navigator', { wakeLock: { request } })
    render(<CookingModeButton />)
    const button = screen.getByRole('button', { name: 'Keep screen on' })
    fireEvent.click(button)
    fireEvent.click(button)
    await act(async () => Promise.resolve())
    expect(release).toHaveBeenCalledOnce()

    request.mockRejectedValue(new Error('low battery'))
    fireEvent.click(button)
    await act(async () => Promise.resolve())
    expect(button).toHaveAttribute('aria-pressed', 'false')
  })
})
