import { render } from '@testing-library/react'
import RssIcon from '@/components/RssIcon'

describe('RssIcon', () => {
  it('draws at the default size, or the one given', () => {
    const { container, rerender } = render(<RssIcon />)
    expect(container.querySelector('svg')).toHaveAttribute('width', '14')
    rerender(<RssIcon size={20} />)
    expect(container.querySelector('svg')).toHaveAttribute('width', '20')
  })
})
