import { Link } from '@/components/ui/link'
import { cn } from '@/lib/cn'
import { SectionHeading } from '@/components/ui/section-heading'
import { Button } from '@/components/ui/button'
import { MenuItem } from '@/components/ui/menu-item'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { TogglePill } from '@/components/ui/toggle-pill'
import { Collapsible } from '@/components/ui/collapsible'

export interface SidebarShelf {
  id: string
  label: string
  count: number
}

export interface SidebarTag {
  name: string
  count: number
}

export type SeriesGroup = 'in-progress' | 'wanted' | 'finished' | 'dropped'

export const SERIES_GROUPS: { id: SeriesGroup; label: string }[] = [
  { id: 'in-progress', label: 'In progress' },
  { id: 'wanted', label: 'Wanted' },
  { id: 'finished', label: 'Finished' },
  { id: 'dropped', label: 'Dropped' }
]

export interface SidebarSeries {
  name: string
  href: string
  read: number
  total: number
  /** Groups the entry; without one the series list is flat. */
  group?: SeriesGroup
}

interface SeriesSection {
  id: SeriesGroup | null
  label: string | null
  items: SidebarSeries[]
}

/** Sections in state order, empty ones dropped; a flat list when nothing has a group. */
export function sectionSeries(series: SidebarSeries[]): SeriesSection[] {
  if (!series.some((s) => s.group)) return [{ id: null, label: null, items: series }]
  return SERIES_GROUPS.map(({ id, label }) => ({
    id,
    label,
    items: series.filter((s) => s.group === id)
  })).filter((section) => section.items.length > 0)
}

/** "2 of 5", or just the count when the total is unknown. */
export function seriesProgress(s: Pick<SidebarSeries, 'read' | 'total'>): string {
  return s.total > 0 ? `${s.read} of ${s.total}` : `${s.read}`
}

interface ShelfSidebarProps {
  shelves: SidebarShelf[]
  allTags?: SidebarTag[]
  selectedShelfId: string | null
  selectedTag: string | null
  onSelectShelf: (id: string) => void
  onSelectTag: (tag: string) => void
  /** Omit on read-only views (public profile) to hide shelf/tag editing. */
  onManage?: () => void
  /** Links to each series page; omit where those pages aren't reachable. */
  series?: SidebarSeries[]
}

function NavItem({
  active,
  onClick,
  label,
  count
}: {
  active: boolean
  onClick: () => void
  label: string
  count: number
}) {
  return (
    <MenuItem
      onClick={onClick}
      aria-current={active ? 'true' : undefined}
      className={cn(
        'justify-between rounded-xl px-3 py-2',
        active ? 'bg-accent/10 text-accent font-medium' : 'text-subtle hover:text-fg'
      )}
    >
      <span className="truncate">{label}</span>
      <span className="ml-2 text-xs text-muted shrink-0">{count}</span>
    </MenuItem>
  )
}

export function ShelfSidebar({
  shelves,
  allTags = [],
  selectedShelfId,
  selectedTag,
  onSelectShelf,
  onSelectTag,
  onManage,
  series = []
}: ShelfSidebarProps) {
  return (
    <>
      <nav
        className="hidden md:flex flex-col gap-1 min-w-44 shrink-0"
        aria-label="Library navigation"
      >
        <SectionHeading level="eyebrow" className="px-3 py-1">
          Shelves
        </SectionHeading>
        {shelves.map((shelf) => (
          <NavItem
            key={shelf.id}
            active={selectedShelfId === shelf.id}
            onClick={() => onSelectShelf(shelf.id)}
            label={shelf.label}
            count={shelf.count}
          />
        ))}

        {allTags.length > 0 && (
          <>
            <div className="my-1 h-px bg-border" />
            <SectionHeading level="eyebrow" className="px-3 py-1">
              Tags
            </SectionHeading>
            {allTags.map((tag) => (
              <NavItem
                key={tag.name}
                active={selectedTag === tag.name}
                onClick={() => onSelectTag(tag.name)}
                label={tag.name}
                count={tag.count}
              />
            ))}
          </>
        )}

        {series.length > 0 && (
          <>
            <div className="my-1 h-px bg-border" />
            <SectionHeading level="eyebrow" className="px-3 py-1">
              Series
            </SectionHeading>
            {sectionSeries(series).map((section) => {
              const items = section.items.map((s) => (
                <Button
                  key={s.name}
                  asChild
                  variant="ghost"
                  className="justify-between rounded-xl px-3 font-normal text-subtle hover:text-fg"
                >
                  <Link href={s.href}>
                    <span className="truncate">{s.name}</span>
                    <span className="ml-2 shrink-0 text-xs text-muted">{seriesProgress(s)}</span>
                  </Link>
                </Button>
              ))
              if (section.id === 'dropped') {
                return (
                  <Collapsible
                    key={section.id}
                    title={`${section.label} (${section.items.length})`}
                    triggerClassName="px-3 py-1 text-xs font-medium uppercase tracking-wide text-muted"
                    className="space-y-1"
                  >
                    {items}
                  </Collapsible>
                )
              }
              return (
                <div key={section.id ?? 'all'} className="flex flex-col gap-1">
                  {section.label && (
                    <span className="px-3 pt-1 text-xs font-medium uppercase tracking-wide text-muted">
                      {section.label}
                    </span>
                  )}
                  {items}
                </div>
              )
            })}
          </>
        )}

        {onManage && (
          <>
            <div className="my-1 h-px bg-border" />
            <MenuItem onClick={onManage} className="rounded-xl px-3 py-2 text-subtle hover:text-fg">
              Edit shelves &amp; tags
            </MenuItem>
          </>
        )}
      </nav>

      <div className="flex md:hidden flex-col gap-2">
        <SegmentedTabs<string>
          aria-label="Shelves"
          value={selectedShelfId}
          onChange={onSelectShelf}
          options={shelves.map((shelf) => ({
            value: shelf.id,
            label: (
              <>
                {shelf.label}
                <span className="ml-1 text-xs opacity-60">{shelf.count}</span>
              </>
            )
          }))}
          className="-mx-1 flex-wrap px-1 pb-1"
        />
        {allTags.length > 0 && (
          <div className="flex flex-wrap gap-2 px-1 pb-1" aria-label="Tags">
            {allTags.map((tag) => (
              <TogglePill
                key={tag.name}
                active={selectedTag === tag.name}
                onClick={() => onSelectTag(tag.name)}
                label={
                  <>
                    {tag.name}
                    <span className="ml-1 opacity-60">{tag.count}</span>
                  </>
                }
                className="shrink-0 px-2 py-1 whitespace-nowrap"
              />
            ))}
          </div>
        )}
        {series.length > 0 && (
          <div className="flex flex-col gap-2 px-1 pb-1" aria-label="Series">
            {sectionSeries(series).map((section) => {
              const chips = (
                <div className="flex flex-wrap gap-2">
                  {section.items.map((s) => (
                    <Button
                      key={s.name}
                      asChild
                      variant="secondary"
                      size="sm"
                      className="max-w-full"
                    >
                      <Link href={s.href}>
                        <span className="truncate">{s.name}</span>
                        <span className="ml-1 shrink-0 opacity-60">{seriesProgress(s)}</span>
                      </Link>
                    </Button>
                  ))}
                </div>
              )
              if (section.id === 'dropped') {
                return (
                  <Collapsible
                    key={section.id}
                    title={`${section.label} (${section.items.length})`}
                    triggerClassName="px-2 py-1 text-xs font-medium uppercase tracking-wide text-muted"
                    className="space-y-1"
                  >
                    {chips}
                  </Collapsible>
                )
              }
              return (
                <div key={section.id ?? 'all'} className="flex flex-col gap-1">
                  {section.label && (
                    <span className="text-xs font-medium uppercase tracking-wide text-muted">
                      {section.label}
                    </span>
                  )}
                  {chips}
                </div>
              )
            })}
          </div>
        )}
      </div>
    </>
  )
}
