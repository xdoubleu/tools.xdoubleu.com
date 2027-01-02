import { render } from '@testing-library/react'
import { OfflinePrefetcher } from './OfflinePrefetcher'
import { prefetchArticles } from '../lib/offlinePrefetch'

vi.mock('../lib/offlinePrefetch', () => ({ prefetchArticles: vi.fn(async () => undefined) }))

describe('OfflinePrefetcher', () => {
  it('warms the stream articles after rendering, and again when the list changes', () => {
    const { rerender } = render(<OfflinePrefetcher ids={['i1', 'i2']} />)
    expect(prefetchArticles).toHaveBeenCalledWith(['i1', 'i2'])
    vi.mocked(prefetchArticles).mockClear()
    rerender(<OfflinePrefetcher ids={['i1', 'i2']} />)
    expect(prefetchArticles).not.toHaveBeenCalled()
    rerender(<OfflinePrefetcher ids={[]} />)
    expect(prefetchArticles).toHaveBeenCalledWith([])
  })
})
