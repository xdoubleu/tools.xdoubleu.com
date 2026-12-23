import { afterEach, describe, expect, it, vi } from 'vitest'
import { fetchRelease } from '@/lib/release'

describe('fetchRelease', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('returns the release the url serves', async () => {
    const fetch = vi.fn().mockResolvedValue({ json: async () => ({ release: 'abc' }) })
    vi.stubGlobal('fetch', fetch)
    await expect(fetchRelease('/release.json')).resolves.toEqual({ release: 'abc' })
    expect(fetch).toHaveBeenCalledWith('/release.json')
  })
})
