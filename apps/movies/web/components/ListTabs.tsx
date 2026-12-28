import { LinkTabs } from '@platform/components/LinkTabs'
import { listHref } from '@/lib/listScope'

type ListTabsProps = { path: string; shared: boolean }

/** Switches a page between the visitor's own list and their family's. */
export function ListTabs({ path, shared }: ListTabsProps) {
  return (
    <LinkTabs
      aria-label="List"
      tabs={[
        { href: path, label: 'Mine' },
        { href: listHref(path, true), label: 'Family' }
      ]}
      current={listHref(path, shared)}
      className="mb-4"
    />
  )
}
