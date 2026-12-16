import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { useRouter, usePathname } from '@/hooks/navigation'
import { FACTORY_CONFIG_PAGES } from '@/lib/apps'

/** Switch between the factory's config pages (Runner / Routines / Repos), under the app tabs. */
export default function FactoryConfigNav() {
  const router = useRouter()
  const pathname = usePathname()
  const current = FACTORY_CONFIG_PAGES.find(
    (p) => pathname === p.href || pathname.startsWith(`${p.href}/`)
  )

  return (
    <div className="mb-4 shrink-0 overflow-x-auto">
      <SegmentedTabs
        aria-label="Factory config pages"
        value={current?.href ?? null}
        onChange={(href) => {
          if (href !== current?.href) router.push(href)
        }}
        options={FACTORY_CONFIG_PAGES.map((p) => ({ value: p.href, label: p.label }))}
      />
    </div>
  )
}
