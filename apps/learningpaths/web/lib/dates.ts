const pad = (n: number) => String(n).padStart(2, '0')

/** "02/01/2026, 03:04" — day first, as the owner prefers. */
export function formatDateTime(value: string | Date): string {
  if (!value) return ''
  const date = typeof value === 'string' ? new Date(value) : value
  if (Number.isNaN(date.getTime())) return ''
  const day = `${pad(date.getDate())}/${pad(date.getMonth() + 1)}/${date.getFullYear()}`
  return `${day}, ${pad(date.getHours())}:${pad(date.getMinutes())}`
}
