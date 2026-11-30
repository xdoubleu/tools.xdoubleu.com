const LABELS: [prefix: string, label: string][] = [
  ['/dashboard/games', 'Stats'],
  ['/dashboard/reading', 'Reading'],
  ['/games/library', 'Library'],
  ['/books/library', 'Library']
]

/** An in-app path (with query) a detail page was opened from, or null when absent or unsafe. */
export function parseFrom(raw: string | null): string | null {
  if (!raw || !raw.startsWith('/') || raw.startsWith('//') || raw.startsWith('/\\')) return null
  return raw
}

/** Appends the page the link sits on, so the detail page can lead back to it. */
export function withFrom(href: string, from: string): string {
  return `${href}${href.includes('?') ? '&' : '?'}from=${encodeURIComponent(from)}`
}

export function originLabel(from: string): string {
  const path = from.split('?')[0]
  if (path === '/') return 'Home'
  return LABELS.find(([prefix]) => path === prefix || path.startsWith(`${prefix}/`))?.[1] ?? 'Back'
}
