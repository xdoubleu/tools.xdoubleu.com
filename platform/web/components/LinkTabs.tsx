import { cn } from '@/lib/cn'

type Tab = { href: string; label: string }

interface LinkTabsProps {
  /** Names the choice for screen readers. */
  'aria-label': string
  tabs: Tab[]
  /** The address of the tab that is open. */
  current: string
  className?: string
}

/** `SegmentedTabs` for pages without a script: each view has an address of its own. */
export function LinkTabs({ 'aria-label': label, tabs, current, className }: LinkTabsProps) {
  return (
    <nav
      aria-label={label}
      className={cn('inline-grid auto-cols-fr grid-flow-col rounded-xl bg-hover p-0.5', className)}
    >
      {tabs.map(({ href, label: name }) => (
        <a
          key={href}
          href={href}
          aria-current={href === current ? 'page' : undefined}
          className="flex min-h-11 min-w-11 items-center justify-center whitespace-nowrap rounded-[10px] px-3 text-sm font-medium text-muted hover:text-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent aria-[current=page]:bg-card aria-[current=page]:text-fg aria-[current=page]:shadow-card"
        >
          {name}
        </a>
      ))}
    </nav>
  )
}
