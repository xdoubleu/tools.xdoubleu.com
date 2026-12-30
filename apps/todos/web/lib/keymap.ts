type ShortcutAction =
  | 'quickAdd'
  | 'help'
  | 'goInbox'
  | 'goToday'
  | 'goUpcoming'
  | 'next'
  | 'prev'
  | 'open'
  | 'complete'
  | 'clear'

export interface KeyInput {
  key: string
  ctrlKey: boolean
  metaKey: boolean
  altKey: boolean
  target: EventTarget | null
}

export interface KeyResult {
  action?: ShortcutAction
  /** True after `g`, waiting for the second key of a go-to chord. */
  pendingG: boolean
}

const SINGLE: Record<string, ShortcutAction> = {
  q: 'quickAdd',
  '?': 'help',
  j: 'next',
  ArrowDown: 'next',
  k: 'prev',
  ArrowUp: 'prev',
  Enter: 'open',
  e: 'complete',
  Escape: 'clear'
}

const GO: Record<string, ShortcutAction> = { i: 'goInbox', t: 'goToday', u: 'goUpcoming' }

interface ShortcutHelp {
  keys: string
  label: string
}

/** What the help page lists, in Todoist's wording. */
export const SHORTCUTS: ShortcutHelp[] = [
  { keys: 'q', label: 'Quick add task' },
  { keys: 'g then i', label: 'Go to Inbox' },
  { keys: 'g then t', label: 'Go to Today' },
  { keys: 'g then u', label: 'Go to Upcoming' },
  { keys: 'j or ↓', label: 'Select next task' },
  { keys: 'k or ↑', label: 'Select previous task' },
  { keys: 'Enter', label: 'Open selected task' },
  { keys: 'e', label: 'Complete selected task' },
  { keys: 'Esc', label: 'Clear selection' },
  { keys: '?', label: 'Show shortcuts' }
]

const TEXT_TAGS = new Set(['INPUT', 'TEXTAREA', 'SELECT'])
const NATIVE_ENTER_TAGS = new Set(['BUTTON', 'A', 'SUMMARY'])

function isElement(target: EventTarget | null): target is HTMLElement {
  return typeof HTMLElement !== 'undefined' && target instanceof HTMLElement
}

/** True where keystrokes are text: inputs, textareas, selects, contenteditable. */
export function isTypingTarget(target: EventTarget | null): boolean {
  if (!isElement(target)) return false
  return TEXT_TAGS.has(target.tagName) || target.isContentEditable
}

/** Maps one keydown to an action; `pendingG` carries the go-to chord between calls. */
export function resolveShortcut(input: KeyInput, pendingG: boolean): KeyResult {
  if (input.ctrlKey || input.metaKey || input.altKey || isTypingTarget(input.target)) {
    return { pendingG: false }
  }
  if (pendingG && GO[input.key]) return { action: GO[input.key], pendingG: false }
  if (input.key === 'g') return { pendingG: true }
  const action = SINGLE[input.key]
  // Enter on a focused button or link activates it natively.
  if (action === 'open' && isElement(input.target) && NATIVE_ENTER_TAGS.has(input.target.tagName)) {
    return { pendingG: false }
  }
  return { action, pendingG: false }
}
