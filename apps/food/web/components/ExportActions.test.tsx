import { fireEvent, render, screen } from '@testing-library/react'
import { ExportActions } from './ExportActions'

const writeText = vi.fn()
const share = vi.fn()

beforeEach(() => {
  writeText.mockReset().mockResolvedValue(undefined)
  share.mockReset().mockRejectedValue(new Error('closed'))
  vi.stubGlobal('navigator', { clipboard: { writeText }, share })
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('ExportActions', () => {
  it('copies and says so, and tells when copying fails', async () => {
    render(<ExportActions text="1 l - Milk" note="List" without={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
    expect(writeText).toHaveBeenCalledWith('1 l - Milk')
    expect(await screen.findByText('Copied.')).toBeInTheDocument()

    writeText.mockRejectedValue(new Error('no'))
    fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
    expect(await screen.findByText(/Could not copy/)).toBeInTheDocument()
  })

  it('shares, or copies where a browser can not', () => {
    render(<ExportActions text="List" note="List" without={[]} />)
    fireEvent.click(screen.getByRole('button', { name: 'Share' }))
    expect(share).toHaveBeenCalledWith({ text: 'List' })
    expect(writeText).not.toHaveBeenCalled()

    vi.stubGlobal('navigator', { clipboard: { writeText } })
    fireEvent.click(screen.getByRole('button', { name: 'Share' }))
    expect(writeText).toHaveBeenCalledWith('List')
  })

  it('keeps what was left out in the download link', () => {
    render(<ExportActions text="List" note="List" without={['Extra']} />)
    expect(screen.getByRole('link', { name: 'Download' })).toHaveAttribute(
      'href',
      '/shoppinglist/export.txt?without=Extra'
    )
  })
})
