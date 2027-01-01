import type { FormEvent } from 'react'

const KEY = 'keep-place'

interface Place {
  path: string
  y: number
}

/** Puts the visitor back at the same scroll position after a form's page load. */
export function restorePlace(
  storage: Pick<Storage, 'getItem' | 'removeItem'> = sessionStorage,
  path = location.pathname,
  scroll: (x: number, y: number) => void = scrollTo
) {
  let saved: Place | null
  try {
    const raw = storage.getItem(KEY)
    // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion -- written above as JSON
    saved = raw ? (JSON.parse(raw) as Place) : null
  } catch {
    saved = null
  }
  storage.removeItem(KEY)
  if (saved && saved.path === path) scroll(0, saved.y)
}

function isInput(field: Element | RadioNodeList | null): field is HTMLInputElement {
  return field !== null && 'value' in field && typeof field.value === 'string'
}

/** Remembers where the page was, and lets a form without JavaScript land on its anchor. */
export function rememberPlace(
  form: HTMLFormElement,
  storage: Pick<Storage, 'setItem'> = sessionStorage,
  path = location.pathname,
  y = scrollY
) {
  const anchor = form.elements.namedItem('anchor')
  if (isInput(anchor)) anchor.value = ''
  storage.setItem(KEY, JSON.stringify({ path, y }))
}

/** Form submit handler for forms with `keep-place`. */
export function keepPlaceSubmit(event: FormEvent<HTMLFormElement>) {
  rememberPlace(event.currentTarget)
}
