import { isTypingTarget, resolveShortcut, SHORTCUTS, type KeyInput } from '@/lib/todos/keymap'

const key = (k: string, extra: Partial<KeyInput> = {}): KeyInput => ({
  key: k,
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  target: document.body,
  ...extra
})

describe('resolveShortcut', () => {
  it.each([
    ['q', 'quickAdd'],
    ['?', 'help'],
    ['j', 'next'],
    ['ArrowDown', 'next'],
    ['k', 'prev'],
    ['ArrowUp', 'prev'],
    ['Enter', 'open'],
    ['e', 'complete'],
    ['Escape', 'clear']
  ])('maps %s to %s', (k, action) => {
    expect(resolveShortcut(key(k), false)).toEqual({ action, pendingG: false })
  })

  it.each([
    ['i', 'goInbox'],
    ['t', 'goToday'],
    ['u', 'goUpcoming']
  ])('maps g then %s to %s', (k, action) => {
    const first = resolveShortcut(key('g'), false)
    expect(first).toEqual({ pendingG: true })
    expect(resolveShortcut(key(k), first.pendingG)).toEqual({ action, pendingG: false })
  })

  it('drops the go-to chord on another key', () => {
    expect(resolveShortcut(key('x'), true)).toEqual({ action: undefined, pendingG: false })
    expect(resolveShortcut(key('t'), false).action).toBeUndefined()
  })

  it('ignores keys with modifiers', () => {
    for (const mod of ['ctrlKey', 'metaKey', 'altKey'] as const) {
      expect(resolveShortcut(key('q', { [mod]: true }), false).action).toBeUndefined()
    }
  })

  it.each(['input', 'textarea', 'select'])('ignores typing in a %s', (tag) => {
    const el = document.createElement(tag)
    expect(resolveShortcut(key('q', { target: el }), false)).toEqual({ pendingG: false })
    expect(resolveShortcut(key('g', { target: el }), false).pendingG).toBe(false)
  })

  it('ignores typing in contenteditable', () => {
    const el = document.createElement('div')
    Object.defineProperty(el, 'isContentEditable', { value: true })
    expect(isTypingTarget(el)).toBe(true)
    expect(resolveShortcut(key('e', { target: el }), false).action).toBeUndefined()
  })

  it('leaves Enter to a focused button or link', () => {
    expect(
      resolveShortcut(key('Enter', { target: document.createElement('button') }), false).action
    ).toBeUndefined()
    expect(
      resolveShortcut(key('Enter', { target: document.createElement('a') }), false).action
    ).toBeUndefined()
  })

  it('lists every shortcut for the help sheet', () => {
    expect(SHORTCUTS.map((s) => s.keys)).toContain('g then u')
  })
})
