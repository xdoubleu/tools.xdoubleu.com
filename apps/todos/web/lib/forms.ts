/** What a form sent for a field; '' when it sent none. */
export function text(form: FormData, key: string): string {
  const value = form.get(key)
  return typeof value === 'string' ? value.trim() : ''
}

/** Where on the page the browser should land after a form: the `anchor` field, as "#task-1". */
export function anchor(form: FormData): string {
  const id = text(form, 'anchor')
  return /^[\w-]+$/.test(id) ? `#${id}` : ''
}
