import { cn } from '@/lib/cn'

interface Choice {
  href: string
  label: string
  active: boolean
  count?: number
}

type ChoiceLinksProps = { 'aria-label': string; choices: Choice[] }

/** Filters as links, which look like `TogglePill`s; they wrap where they don't fit. */
export function ChoiceLinks({ 'aria-label': label, choices }: ChoiceLinksProps) {
  return (
    <nav aria-label={label} className="flex flex-wrap gap-2">
      {choices.map(({ href, label: name, active, count }) => (
        <a
          key={name}
          href={href}
          aria-current={active ? 'true' : undefined}
          className={cn(
            'inline-flex min-h-11 min-w-11 items-center justify-center gap-1.5 rounded-xl border px-3 text-sm font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
            active ? 'border-accent bg-accent/10 text-fg' : 'border-border text-muted hover:text-fg'
          )}
        >
          {name}
          {count !== undefined && <span className="tabular-nums">{count}</span>}
        </a>
      ))}
    </nav>
  )
}
