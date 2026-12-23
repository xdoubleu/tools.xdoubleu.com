import { usePathname, useRouter } from '@/hooks/navigation'
import { useSharedList } from '@/hooks/useSharedList'
import { listHref } from '@/lib/listScope'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'

const OPTIONS = [
  { value: 'solo', label: 'Mine' },
  { value: 'shared', label: 'Family' }
]

type ListSwitchProps = { className?: string }

/** Switches a page between the caller's own list and the family's shared one. */
export default function ListSwitch({ className }: ListSwitchProps) {
  const router = useRouter()
  const pathname = usePathname()
  const shared = useSharedList()
  return (
    <SegmentedTabs
      aria-label="List"
      className={className}
      value={shared ? 'shared' : 'solo'}
      options={OPTIONS}
      onChange={(next) => router.replace(listHref(pathname, next === 'shared'))}
    />
  )
}
