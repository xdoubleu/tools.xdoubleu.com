import { create } from '@bufbuild/protobuf'
import { render, screen } from '@testing-library/react'
import { GetNotificationSettingsResponseSchema } from '@/lib/gen/observability/v1/observability_pb'
import FeedsNotificationSettingsCard from '@/components/monitoring/FeedsNotificationSettingsCard'

const mockUseNotificationSettings = vi.fn()
vi.mock('@/hooks/useNotificationSettings', () => ({
  useNotificationSettings: () => mockUseNotificationSettings(),
  useUpdateNotificationSettings: () => vi.fn()
}))

const mockUseCurrentUser = vi.fn()
vi.mock('@/hooks/useAuth', () => ({
  useCurrentUser: () => mockUseCurrentUser()
}))

describe('FeedsNotificationSettingsCard', () => {
  beforeEach(() => {
    mockUseCurrentUser.mockReturnValue({ data: { role: 'admin' } })
  })

  it('renders nothing for non-admins, who cannot change the global toggles', () => {
    mockUseCurrentUser.mockReturnValue({ data: { role: 'user' } })
    mockUseNotificationSettings.mockReturnValue({ data: undefined })
    const { container } = render(<FeedsNotificationSettingsCard />)
    expect(container).toBeEmptyDOMElement()
  })

  it('renders unhealthy_feeds and open_feed_items, not the monitoring-owned sources', () => {
    mockUseNotificationSettings.mockReturnValue({
      data: create(GetNotificationSettingsResponseSchema, {
        settings: [
          { sourceKey: 'sentry_issues', enabled: true },
          { sourceKey: 'failing_dependency_prs', enabled: true },
          { sourceKey: 'unhealthy_feeds', enabled: false },
          { sourceKey: 'open_feed_items', enabled: true }
        ]
      })
    })
    render(<FeedsNotificationSettingsCard />)

    expect(screen.getByText('Unhealthy feeds')).toBeInTheDocument()
    expect(screen.getByText('Open feed items')).toBeInTheDocument()
    expect(screen.queryByText('Sentry issues')).not.toBeInTheDocument()
    expect(screen.queryByText('Failing dependency PRs')).not.toBeInTheDocument()
    expect(
      screen.getByRole('checkbox', { name: 'Email notifications for Unhealthy feeds' })
    ).not.toBeChecked()
    expect(
      screen.getByRole('checkbox', { name: 'Email notifications for Open feed items' })
    ).toBeChecked()
  })

  it('shows a loading state without data', () => {
    mockUseNotificationSettings.mockReturnValue({ data: undefined })
    render(<FeedsNotificationSettingsCard />)
    expect(screen.getByText('Loading…')).toBeInTheDocument()
  })
})
