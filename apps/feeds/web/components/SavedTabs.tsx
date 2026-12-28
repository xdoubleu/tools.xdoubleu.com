import { LinkTabs } from '@platform/components/LinkTabs'

type SavedTabsProps = { current: '/saved' | '/hidden' }

/** What isn't in the stream: saved for later, or hidden from it. */
export function SavedTabs({ current }: SavedTabsProps) {
  return (
    <LinkTabs
      aria-label="Items outside the stream"
      className="mb-4"
      current={current}
      tabs={[
        { href: '/saved', label: 'Bookmarked' },
        { href: '/hidden', label: 'Hidden' }
      ]}
    />
  )
}
