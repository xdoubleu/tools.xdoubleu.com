import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import FeedDailyEmailCard from '@/components/feeds/FeedDailyEmailCard'

const mockUseEmailPreferences = vi.fn()
const mockSetDailyEmail = vi.fn()
vi.mock('@/hooks/useFeeds', () => ({
  useEmailPreferences: () => mockUseEmailPreferences(),
  useSetDailyEmail: () => mockSetDailyEmail
}))

describe('FeedDailyEmailCard', () => {
  beforeEach(() => {
    mockSetDailyEmail.mockReset().mockResolvedValue(undefined)
  })

  it('shows a loading state until the preference arrives', () => {
    mockUseEmailPreferences.mockReturnValue({ data: undefined })
    render(<FeedDailyEmailCard />)
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
  })

  it('opts out when the box is unchecked', () => {
    mockUseEmailPreferences.mockReturnValue({ data: { dailyEmail: true } })
    render(<FeedDailyEmailCard />)

    const box = screen.getByRole('checkbox', { name: /email me my top items/i })
    expect(box).toBeChecked()
    fireEvent.click(box)

    expect(mockSetDailyEmail).toHaveBeenCalledWith(false)
  })

  it('reflects an opted-out user and shows an error when saving fails', async () => {
    mockUseEmailPreferences.mockReturnValue({ data: { dailyEmail: false } })
    mockSetDailyEmail.mockRejectedValue(new Error('boom'))
    render(<FeedDailyEmailCard />)

    const box = screen.getByRole('checkbox')
    expect(box).not.toBeChecked()
    fireEvent.click(box)

    await waitFor(() => expect(screen.getByText(/couldn't save/i)).toBeInTheDocument())
  })
})
