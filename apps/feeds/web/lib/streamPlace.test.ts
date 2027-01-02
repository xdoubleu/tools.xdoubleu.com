import { readStreamPlace, rememberStreamPlace, takeStreamPlace } from './streamPlace'

beforeEach(() => {
  sessionStorage.clear()
})

describe('streamPlace', () => {
  it('remembers the stream path and scroll, and takes it once', () => {
    rememberStreamPlace('/?show=40', 300)
    expect(takeStreamPlace('/?show=40&read=i1')).toEqual({ path: '/?show=40', y: 300 })
    rememberStreamPlace('/?show=40', 300)
    expect(readStreamPlace()).toEqual({ path: '/?show=40', y: 300 })
    expect(takeStreamPlace('/?show=40')).toEqual({ path: '/?show=40', y: 300 })
    expect(readStreamPlace()).toBeNull()
  })

  it('leaves another stream page alone, and handles missing or broken storage', () => {
    rememberStreamPlace('/', 300)
    expect(takeStreamPlace('/today')).toBeNull()
    rememberStreamPlace('/', 300)
    expect(readStreamPlace()).toEqual({ path: '/', y: 300 })
    sessionStorage.setItem('feeds:stream-place', 'not json')
    expect(readStreamPlace()).toBeNull()
    sessionStorage.setItem('feeds:stream-place', '{"path":1}')
    expect(readStreamPlace()).toBeNull()
    sessionStorage.removeItem('feeds:stream-place')
    expect(takeStreamPlace('/')).toBeNull()
  })
})
