import { readFileSync } from 'node:fs'
import path from 'node:path'

const file = path.resolve(import.meta.dirname, '../../../web/public/keep-place.js')
const script = readFileSync(file, 'utf8')

const KEY = 'keep-place'

/** Opens a page with the script, scrolled down 300 pixels; returns what it did. */
function open(kept: Map<string, string>, pathname = '/todos') {
  const scrolls: number[] = []
  const submits: ((event: object) => void)[] = []
  const document = {
    addEventListener: (_: string, listen: (event: object) => void) => submits.push(listen)
  }
  const sessionStorage = {
    getItem: (key: string) => kept.get(key) ?? null,
    setItem: (key: string, value: string) => kept.set(key, value),
    removeItem: (key: string) => kept.delete(key)
  }
  const scrollTo = (_: number, y: number) => scrolls.push(y)
  new Function('document', 'location', 'sessionStorage', 'scrollTo', 'scrollY', script)(
    document,
    { pathname },
    sessionStorage,
    scrollTo,
    300
  )
  const submit = (keeps: boolean) => {
    const anchor = { value: 'task-1' }
    const target = { hasAttribute: () => keeps, elements: { namedItem: () => anchor } }
    submits.forEach((listen) => listen({ target }))
    return anchor.value
  }
  return { scrolls, submit }
}

describe('keep-place.js', () => {
  it('brings the visitor back to where they were, once', () => {
    const kept = new Map<string, string>()
    // Without an anchor in the address, nothing else moves the page.
    expect(open(kept).submit(true)).toBe('')
    expect(open(kept).scrolls).toEqual([300])
    expect(open(kept).scrolls).toEqual([])
  })

  it('does nothing on another page', () => {
    const kept = new Map([[KEY, JSON.stringify({ path: '/todos', y: 300 })]])
    expect(open(kept, '/todos/today').scrolls).toEqual([])
    expect(kept.size).toBe(0)
  })

  it('leaves other forms alone', () => {
    const kept = new Map<string, string>()
    expect(open(kept).submit(false)).toBe('task-1')
    expect(kept.size).toBe(0)
  })
})
