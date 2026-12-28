import { render, screen, fireEvent } from '@testing-library/react'
import ResourceLinkPicker from './ResourceLinkPicker'

describe('ResourceLinkPicker — unlinked', () => {
  it('shows nothing', () => {
    const { container } = render(<ResourceLinkPicker onUnlink={vi.fn()} />)
    expect(container).toBeEmptyDOMElement()
  })
})

describe('ResourceLinkPicker — linked book', () => {
  it('shows the linked book and unlinks on click', () => {
    const onUnlink = vi.fn()
    render(
      <ResourceLinkPicker
        linkedBook={{ id: 'b1', title: 'The Go Programming Language' }}
        onUnlink={onUnlink}
      />
    )
    expect(screen.getByText(/The Go Programming Language/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Unlink' }))
    expect(onUnlink).toHaveBeenCalled()
  })
})

describe('ResourceLinkPicker — linked feed item', () => {
  it('shows the linked feed item and unlinks on click', () => {
    const onUnlink = vi.fn()
    render(
      <ResourceLinkPicker
        linkedFeedItem={{ id: 'f1', title: 'An Interesting Article' }}
        onUnlink={onUnlink}
      />
    )
    expect(screen.getByText(/An Interesting Article/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Unlink' }))
    expect(onUnlink).toHaveBeenCalled()
  })

  it('prefers the linked book branch when both are somehow set', () => {
    render(
      <ResourceLinkPicker
        linkedBook={{ id: 'b1', title: 'Book Wins' }}
        linkedFeedItem={{ id: 'f1', title: 'Feed Loses' }}
        onUnlink={vi.fn()}
      />
    )
    expect(screen.getByText(/Book Wins/)).toBeInTheDocument()
    expect(screen.queryByText(/Feed Loses/)).not.toBeInTheDocument()
  })
})
