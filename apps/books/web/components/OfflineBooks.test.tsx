import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import OfflineBooks from './OfflineBooks'
import { readKept, removeKept, type KeptBook } from '../lib/offlineBooks'

vi.mock('../lib/offlineBooks', () => ({
  readKept: vi.fn(),
  removeKept: vi.fn()
}))

const kept: KeptBook = {
  bookId: 'b1',
  entryId: 'e-tombs',
  title: 'The Tombs of Atuan',
  format: 'epub',
  keptAt: '2029-01-01T00:00:00Z'
}

beforeEach(() => {
  vi.mocked(readKept).mockReturnValue([])
  vi.mocked(removeKept).mockResolvedValue(undefined)
})

describe('OfflineBooks', () => {
  it('says when no book is kept', () => {
    render(<OfflineBooks />)
    expect(screen.getByText(/No books kept on this device yet/)).toBeInTheDocument()
  })

  it('lists kept books with a reader link and removes one', async () => {
    vi.mocked(readKept).mockReturnValueOnce([kept])
    render(<OfflineBooks />)
    expect(screen.getByText('The Tombs of Atuan')).toBeInTheDocument()
    expect(screen.getByText('EPUB · kept on this device')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Read' })).toHaveAttribute('href', '/e-tombs/read')
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))
    await waitFor(() => expect(removeKept).toHaveBeenCalledWith('b1'))
    expect(screen.getByText(/No books kept on this device yet/)).toBeInTheDocument()
  })

  it('shows progress while removing', async () => {
    vi.mocked(readKept).mockReturnValueOnce([{ ...kept, format: 'pdf' }])
    let finish: () => void = () => {}
    vi.mocked(removeKept).mockReturnValue(new Promise((resolve) => (finish = resolve)))
    render(<OfflineBooks />)
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))
    expect(screen.getByRole('button', { name: 'Removing…' })).toBeDisabled()
    finish()
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Removing…' })).toBeNull())
  })
})
