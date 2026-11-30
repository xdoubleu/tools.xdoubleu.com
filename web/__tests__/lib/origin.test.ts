import { originLabel, parseFrom, withFrom } from '@/lib/origin'

describe('origin', () => {
  it('accepts only in-app paths', () => {
    expect(parseFrom('/dashboard/games?x=1')).toBe('/dashboard/games?x=1')
    expect(parseFrom(null)).toBeNull()
    expect(parseFrom('')).toBeNull()
    expect(parseFrom('https://evil.example')).toBeNull()
    expect(parseFrom('//evil.example')).toBeNull()
    expect(parseFrom('/\\evil.example')).toBeNull()
  })

  it('appends from to a link, with or without a query', () => {
    expect(withFrom('/games/1', '/games/library?shelf=done')).toBe(
      '/games/1?from=%2Fgames%2Flibrary%3Fshelf%3Ddone'
    )
    expect(withFrom('/games/1?a=b', '/x')).toBe('/games/1?a=b&from=%2Fx')
  })

  it('labels known origins', () => {
    expect(originLabel('/dashboard/games')).toBe('Stats')
    expect(originLabel('/dashboard/reading')).toBe('Reading')
    expect(originLabel('/games/library?shelf=done')).toBe('Library')
    expect(originLabel('/books/library')).toBe('Library')
    expect(originLabel('/')).toBe('Home')
    expect(originLabel('/other')).toBe('Back')
  })
})
