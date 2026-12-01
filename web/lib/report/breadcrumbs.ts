const MAX_ENTRIES = 30
const MAX_LABEL = 60

const trail: string[] = []

function push(entry: string): void {
  trail.push(entry)
  if (trail.length > MAX_ENTRIES) trail.shift()
}

/** Notes a page the person opened; the query string is dropped. */
export function recordRoute(pathname: string): void {
  push(`route ${pathname}`)
}

/** Notes a click on a button or link by its label; never reads a field's value. */
export function recordClick(target: EventTarget | null): void {
  if (!(target instanceof Element)) return
  const el = target.closest('button, a, [role="button"], [role="menuitem"], [role="tab"]')
  if (!el) return
  const label = (el.getAttribute('aria-label') ?? el.textContent ?? '')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, MAX_LABEL)
  if (label) push(`click ${label}`)
}

/** The recorded entries, oldest first. */
export function breadcrumbTrail(): string[] {
  return [...trail]
}

export function clearBreadcrumbs(): void {
  trail.length = 0
}
