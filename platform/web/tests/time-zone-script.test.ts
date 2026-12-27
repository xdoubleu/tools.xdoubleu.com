import { readFileSync } from 'node:fs'
import path from 'node:path'

const file = path.resolve(import.meta.dirname, '../../../web/public/time-zone.js')
const script = readFileSync(file, 'utf8')

/** Runs the script in a browser with these cookies; `keeps` is off when cookies are blocked. */
function visit(cookies: string[], protocol = 'https:', keeps = true) {
  const set: string[] = []
  const reloads: string[] = []
  const document = {
    get cookie() {
      return cookies.join('; ')
    },
    set cookie(value: string) {
      set.push(value)
      if (keeps) cookies.push(value.split(';')[0])
    }
  }
  const location = {
    protocol,
    pathname: '/polls/p1',
    search: '?saved',
    replace: (url: string) => reloads.push(url)
  }
  const intl = {
    DateTimeFormat: () => ({ resolvedOptions: () => ({ timeZone: 'Europe/London' }) })
  }
  new Function('document', 'location', 'Intl', script)(document, location, intl)
  return { set, reloads }
}

const cookie = 'time_zone=Europe%2FLondon'

describe('time-zone.js', () => {
  it('tells the time zone on the first visit, and asks for the page once more', () => {
    const { set, reloads } = visit(['a=b'])
    expect(set).toEqual([`${cookie}; path=/; max-age=31536000; samesite=lax; secure`])
    expect(reloads).toEqual(['/polls/p1?saved'])
  })

  it('does nothing when the server knows it', () => {
    expect(visit(['a=b', cookie])).toEqual({ set: [], reloads: [] })
  })

  it('works on a local address without https', () => {
    expect(visit([], 'http:').set[0]).not.toContain('secure')
  })

  it('does not keep asking when cookies are blocked', () => {
    expect(visit([], 'https:', false).reloads).toEqual([])
  })
})
