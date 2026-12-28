import { LinkTabs } from '@platform/components/LinkTabs'
import { listHref } from '@/lib/listScope'

type ListTabsProps = { path: string; shared: boolean }

/** Switches a page between the visitor's own taste and that of their family's shared list. */
export function ListTabs({ path, shared }: ListTabsProps) {
  return (
    <div className="mb-6 space-y-2">
      <LinkTabs
        aria-label="List"
        tabs={[
          { href: path, label: 'Mine' },
          { href: listHref(path, true), label: 'Family' }
        ]}
        current={listHref(path, shared)}
      />
      {shared && (
        <p className="text-sm text-muted">
          The family’s shared movies &amp; series list, read as one person. Your own taste stays
          separate.
        </p>
      )}
    </div>
  )
}
