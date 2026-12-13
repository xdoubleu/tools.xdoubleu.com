import { fireEvent, render, screen } from '@testing-library/react'
import FeedSuggestionsNudge from '@/components/feeds/FeedSuggestionsNudge'

const mockRules = vi.fn()
const mockDrops = vi.fn()
vi.mock('@/hooks/useFeedRuleSuggestions', () => ({ useFilterRuleSuggestions: () => mockRules() }))
vi.mock('@/hooks/useFeedDropSuggestions', () => ({ useDropSuggestions: () => mockDrops() }))

const rule = { feedId: 'f1', category: 'Sports' }
const drop = { feedId: 'f2' }

describe('FeedSuggestionsNudge', () => {
  beforeEach(() => {
    window.localStorage.clear()
    mockRules.mockReturnValue({ data: { suggestions: [] } })
    mockDrops.mockReturnValue({ data: { suggestions: [] } })
  })

  it('renders nothing without suggestions', () => {
    const { container } = render(<FeedSuggestionsNudge />)
    expect(container).toBeEmptyDOMElement()
  })

  it('links rule suggestions to the settings sheet', () => {
    mockRules.mockReturnValue({ data: { suggestions: [rule, { ...rule, category: 'Ads' }] } })
    render(<FeedSuggestionsNudge />)
    expect(screen.getByText('2 suggested filters to tidy your stream.')).toBeVisible()
    expect(screen.getByRole('link', { name: 'Review filters' })).toHaveAttribute(
      'href',
      '/feeds?sheet=settings'
    )
    expect(screen.queryByRole('link', { name: 'Review feeds' })).not.toBeInTheDocument()
  })

  it('links drop suggestions to the manage sheet', () => {
    mockDrops.mockReturnValue({ data: { suggestions: [drop] } })
    render(<FeedSuggestionsNudge />)
    expect(screen.getByText('1 feed worth dropping to tidy your stream.')).toBeVisible()
    expect(screen.getByRole('link', { name: 'Review feeds' })).toHaveAttribute(
      'href',
      '/feeds?sheet=manage'
    )
    expect(screen.queryByRole('link', { name: 'Review filters' })).not.toBeInTheDocument()
  })

  it('mentions both kinds', () => {
    mockRules.mockReturnValue({ data: { suggestions: [rule] } })
    mockDrops.mockReturnValue({ data: { suggestions: [drop] } })
    render(<FeedSuggestionsNudge />)
    expect(
      screen.getByText('1 suggested filter and 1 feed worth dropping to tidy your stream.')
    ).toBeVisible()
  })

  it('stays dismissed until the suggestions change', () => {
    mockRules.mockReturnValue({ data: { suggestions: [rule] } })
    const { container, rerender } = render(<FeedSuggestionsNudge />)
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(container).toBeEmptyDOMElement()

    rerender(<FeedSuggestionsNudge />)
    expect(container).toBeEmptyDOMElement()

    mockRules.mockReturnValue({ data: { suggestions: [rule, { ...rule, category: 'Ads' }] } })
    rerender(<FeedSuggestionsNudge />)
    expect(screen.getByRole('link', { name: 'Review filters' })).toBeVisible()
  })

  it('stays dismissed across visits', () => {
    mockRules.mockReturnValue({ data: { suggestions: [rule] } })
    const first = render(<FeedSuggestionsNudge />)
    fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    first.unmount()
    const { container } = render(<FeedSuggestionsNudge />)
    expect(container).toBeEmptyDOMElement()
  })
})
