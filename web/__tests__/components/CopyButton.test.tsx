import { act, fireEvent, render, screen } from '@testing-library/react'
import { CopyButton } from '@platform/components/CopyButton'

interface Clipboard {
  writeText: ReturnType<typeof vi.fn>
}

function clipboardWith(copy: Clipboard | undefined) {
  Object.defineProperty(navigator, 'clipboard', { value: copy, configurable: true })
}

function open(clipboard?: Clipboard, field = true) {
  clipboardWith(clipboard ?? { writeText: vi.fn(async () => undefined) })
  render(
    <>
      {field && <input id="share-link" value="https://polls.xdoubleu.com/vote/tok" readOnly />}
      <CopyButton target="share-link" />
    </>
  )
}

afterEach(() => {
  vi.useRealTimers()
})

describe('CopyButton', () => {
  it('copies the field value and says so for two seconds', async () => {
    vi.useFakeTimers()
    const writeText = vi.fn(async () => undefined)
    open({ writeText })
    const button = screen.getByRole('button', { name: 'Copy' })

    await act(async () => {
      fireEvent.click(button)
      await Promise.resolve()
    })
    expect(writeText).toHaveBeenCalledWith('https://polls.xdoubleu.com/vote/tok')
    expect(button).toHaveTextContent('Copied')

    await act(async () => {
      vi.advanceTimersByTime(1999)
    })
    expect(button).toHaveTextContent('Copied')

    await act(async () => {
      vi.advanceTimersByTime(1)
    })
    expect(button).toHaveTextContent('Copy')
  })

  it('leaves the label alone when the field is missing', () => {
    const writeText = vi.fn(async () => undefined)
    open({ writeText }, false)
    fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
    expect(writeText).not.toHaveBeenCalled()
    expect(screen.getByRole('button')).toHaveTextContent('Copy')
  })

  it('leaves the label alone when the clipboard is missing or refuses', async () => {
    open(undefined)
    clipboardWith(undefined)
    fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
    expect(screen.getByRole('button')).toHaveTextContent('Copy')

    clipboardWith({
      writeText: vi.fn(async () => Promise.reject(new Error('denied')))
    })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
      await Promise.resolve()
    })
    expect(screen.getByRole('button')).toHaveTextContent('Copy')
  })
})
