/** A datetime-local value as an RFC 3339 instant; empty stays empty. */
export function deadlineInstant(local: string): string {
  return local === '' ? '' : new Date(local).toISOString()
}

/** An RFC 3339 instant as a datetime-local value in the browser's zone. */
export function deadlineInputValue(iso: string): string {
  if (!iso) return ''
  const at = new Date(iso)
  const shifted = new Date(at.getTime() - at.getTimezoneOffset() * 60_000)
  return shifted.toISOString().slice(0, 16)
}
