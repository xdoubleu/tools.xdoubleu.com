import { fireEvent, render, screen, within } from '@testing-library/react'

const mockImportBooks = vi.fn()

vi.mock('@/hooks/useBooks', () => ({
  useImportBooks: () => mockImportBooks
}))

vi.mock('@/components/books/BulkBookUploader', () => ({
  __esModule: true,
  default: () => <div data-testid="bulk-uploader" />
}))

vi.mock('@/components/books/KoboSetup', () => ({
  __esModule: true,
  default: () => <div data-testid="kobo-setup" />
}))

vi.mock('@/components/books/KoboDevices', () => ({
  __esModule: true,
  default: () => <div data-testid="kobo-devices" />
}))

vi.mock('@/components/books/OfflineBooksSettings', () => ({
  __esModule: true,
  default: () => <div data-testid="offline-books-settings" />
}))

const mockUseCurrentUser = vi.fn()
vi.mock('@/hooks/useAuth', () => ({ useCurrentUser: () => mockUseCurrentUser() }))

vi.mock('swr', () => ({ __esModule: true, mutate: vi.fn(), default: vi.fn() }))

import BooksSettingsClient from '@/components/books/BooksSettingsClient'

describe('BooksSettingsClient', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockUseCurrentUser.mockReturnValue({ data: undefined })
  })

  it('links admins to the admin tools', () => {
    mockUseCurrentUser.mockReturnValue({ data: { role: 'admin' } })
    render(<BooksSettingsClient />)
    expect(screen.getByRole('link', { name: 'Open admin tools' })).toHaveAttribute(
      'href',
      '/books/admin'
    )
  })

  it('hides the admin tools from non-admins and while loading', () => {
    const { unmount } = render(<BooksSettingsClient />)
    expect(screen.queryByRole('link', { name: 'Open admin tools' })).not.toBeInTheDocument()
    unmount()
    mockUseCurrentUser.mockReturnValue({ data: { role: 'user' } })
    render(<BooksSettingsClient />)
    expect(screen.queryByRole('link', { name: 'Open admin tools' })).not.toBeInTheDocument()
  })

  it('includes the offline books section', () => {
    render(<BooksSettingsClient />)
    expect(screen.getByTestId('offline-books-settings')).toBeInTheDocument()
  })

  it('renders the Books settings heading', () => {
    render(<BooksSettingsClient />)
    expect(screen.getByRole('heading', { name: 'Books settings' })).toBeInTheDocument()
  })

  it('names the page last in the breadcrumb', () => {
    render(<BooksSettingsClient />)
    expect(
      within(screen.getByRole('navigation', { name: 'Breadcrumb' })).getByText('Settings')
    ).toBeInTheDocument()
  })

  it('renders a breadcrumb link back to /books/library', () => {
    render(<BooksSettingsClient />)
    expect(screen.getByRole('link', { name: 'Books' })).toHaveAttribute('href', '/books/library')
  })

  it('renders the Import books section', () => {
    render(<BooksSettingsClient />)
    expect(screen.getByText('Import books')).toBeInTheDocument()
    expect(screen.getByText('Import CSV')).toBeInTheDocument()
  })

  it('opens the CSV file picker from the Import CSV button', () => {
    render(<BooksSettingsClient />)
    const input = screen.getByTestId('csv-input') as HTMLInputElement
    const click = vi.spyOn(input, 'click')
    fireEvent.click(screen.getByRole('button', { name: 'Import CSV' }))
    expect(click).toHaveBeenCalled()
  })

  it('renders the Upload ebooks section with BulkBookUploader', () => {
    render(<BooksSettingsClient />)
    expect(screen.getByText('Upload ebooks')).toBeInTheDocument()
    expect(screen.getByTestId('bulk-uploader')).toBeInTheDocument()
  })

  it('renders the Kobo section header', () => {
    render(<BooksSettingsClient />)
    expect(screen.getByText('Kobo')).toBeInTheDocument()
  })

  it('renders the KoboSetup component', () => {
    render(<BooksSettingsClient />)
    expect(screen.getByTestId('kobo-setup')).toBeInTheDocument()
  })

  it('renders the KoboDevices component', () => {
    render(<BooksSettingsClient />)
    expect(screen.getByTestId('kobo-devices')).toBeInTheDocument()
  })

  it('renders the Connected devices heading', () => {
    render(<BooksSettingsClient />)
    expect(screen.getByText('Connected devices')).toBeInTheDocument()
  })

  it('does not show resync or find-duplicates on the settings page', () => {
    render(<BooksSettingsClient />)
    expect(screen.queryByTestId('resync-books-btn')).not.toBeInTheDocument()
    expect(screen.queryByTestId('find-duplicates-btn')).not.toBeInTheDocument()
  })

  it('does not show an RSS feeds section (feed management moved to /feeds)', () => {
    render(<BooksSettingsClient />)
    expect(screen.queryByText('RSS feeds')).not.toBeInTheDocument()
  })

  it('announces the CSV import result', async () => {
    mockImportBooks.mockResolvedValue({ importedCount: 2 })
    render(<BooksSettingsClient />)
    fireEvent.change(screen.getByTestId('csv-input'), {
      target: { files: [new File(['title\nDune'], 'books.csv', { type: 'text/csv' })] }
    })
    expect(await screen.findByText('Imported 2 book(s).')).toHaveAttribute('role', 'status')
  })
})
