import { fireEvent, render } from '@testing-library/react'
import { keepPlaceSubmit, rememberPlace, restorePlace } from '@platform/lib/keepPlace'

const storageOf = (initial: Record<string, string> = {}) => {
  const kept = new Map(Object.entries(initial))
  return {
    kept,
    getItem: (key: string) => kept.get(key) ?? null,
    setItem: (key: string, value: string) => void kept.set(key, value),
    removeItem: (key: string) => void kept.delete(key)
  }
}

describe('restorePlace', () => {
  it('brings the visitor back to where they were, once', () => {
    const storage = storageOf({
      'keep-place': JSON.stringify({ path: '/today', y: 300 })
    })
    const scrolls: number[] = []
    restorePlace(storage, '/today', (_x, y) => scrolls.push(y))
    expect(scrolls).toEqual([300])
    expect(storage.kept.size).toBe(0)
    restorePlace(storage, '/today', (_x, y) => scrolls.push(y))
    expect(scrolls).toEqual([300])
  })

  it('does nothing on another page or for bad storage', () => {
    const scrolls: number[] = []
    const other = storageOf({ 'keep-place': JSON.stringify({ path: '/', y: 300 }) })
    restorePlace(other, '/today', (_x, y) => scrolls.push(y))
    expect(scrolls).toEqual([])
    expect(other.kept.size).toBe(0)
    restorePlace(storageOf({ 'keep-place': 'not json' }), '/', (_x, y) => scrolls.push(y))
    expect(scrolls).toEqual([])
  })
})

describe('keepPlaceSubmit', () => {
  it('remembers the scroll place and clears the anchor for the server', () => {
    const storage = storageOf()
    const form = document.createElement('form')
    form.innerHTML = '<input name="anchor" value="task-1" />'
    expect(rememberPlace(form, storage, '/', 300)).toBeUndefined()
    expect(form.querySelector<HTMLInputElement>('input')?.value).toBe('')
    expect(storage.kept.get('keep-place')).toBe(JSON.stringify({ path: '/', y: 300 }))
  })

  it('runs from a form submit', () => {
    sessionStorage.clear()
    const { container } = render(
      <form onSubmit={keepPlaceSubmit}>
        <input name="anchor" defaultValue="task-1" />
      </form>
    )
    fireEvent.submit(container.querySelector('form')!)
    expect(container.querySelector<HTMLInputElement>('input')?.value).toBe('')
    expect(sessionStorage.getItem('keep-place')).toBe(
      JSON.stringify({ path: window.location.pathname, y: window.scrollY })
    )
  })
})
