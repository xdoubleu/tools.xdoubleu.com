import { normalizeDataRequest, normalizedPageUrl } from '../lib/requestUrl.server'

describe('normalizedPageUrl', () => {
  it('removes the data suffix from page requests', () => {
    expect(normalizedPageUrl('http://localhost/today.data?x=1')).toBe('http://localhost/today?x=1')
    expect(normalizedPageUrl('http://localhost/a/b/_.data')).toBe('http://localhost/a/b/')
    expect(normalizedPageUrl('http://localhost/_.data?x=1&_routes=root')).toBe(
      'http://localhost/?x=1'
    )
  })

  it('leaves a plain page address alone', () => {
    expect(normalizedPageUrl('http://localhost/today?x=1')).toBe('http://localhost/today?x=1')
  })
})

describe('normalizeDataRequest', () => {
  it('changes a data request URL in place', () => {
    const request = new Request('http://localhost/today.data?x=1')
    normalizeDataRequest({ request })
    expect(request.url).toBe('http://localhost/today?x=1')
    const plain = new Request('http://localhost/today')
    normalizeDataRequest({ request: plain })
    expect(plain.url).toBe('http://localhost/today')
  })
})
