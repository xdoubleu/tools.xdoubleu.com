import { create } from '@bufbuild/protobuf'
import { render, screen } from '@testing-library/react'
import { GetUnhealthyFeedsResponseSchema } from '@/lib/gen/feeds/v1/feeds_pb'
import UnhealthyFeedsCard from './UnhealthyFeedsCard'

describe('UnhealthyFeedsCard', () => {
  it('shows a loading state without data', () => {
    render(<UnhealthyFeedsCard data={undefined} />)
    expect(screen.getByText('Loading…')).toBeInTheDocument()
  })

  it('shows an all-healthy message when there are no unhealthy feeds', () => {
    const data = create(GetUnhealthyFeedsResponseSchema, { feeds: [] })
    render(<UnhealthyFeedsCard data={data} />)
    expect(screen.getByText('All feeds are healthy.')).toBeInTheDocument()
  })

  it('lists unhealthy feeds with their error and failure count', () => {
    const data = create(GetUnhealthyFeedsResponseSchema, {
      feeds: [
        {
          title: 'Broken Feed',
          url: 'https://example.com/feed.xml',
          lastError: 'timeout fetching feed',
          consecutiveFailures: 5
        }
      ]
    })

    render(<UnhealthyFeedsCard data={data} />)
    expect(screen.getByText('Broken Feed')).toBeInTheDocument()
    expect(screen.getByText('timeout fetching feed')).toBeInTheDocument()
    expect(screen.getByText('5 failure(s)')).toBeInTheDocument()
  })
})
