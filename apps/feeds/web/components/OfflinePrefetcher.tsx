import { useEffect } from 'react'
import { prefetchArticles } from '../lib/offlinePrefetch'

interface OfflinePrefetcherProps {
  ids: string[]
}

/** Warms the stream articles in the offline page cache after hydration. */
export function OfflinePrefetcher({ ids }: OfflinePrefetcherProps) {
  const key = ids.join('|')
  useEffect(() => {
    void prefetchArticles(key ? key.split('|') : [])
  }, [key])
  return null
}
