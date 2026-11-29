import { useEffect } from 'react'
import { usePathname } from '@/hooks/navigation'
import { recordClick, recordRoute } from '@/lib/report/breadcrumbs'

/** Feeds the in-memory trail a problem report attaches: pages opened and controls clicked. */
export default function BreadcrumbRecorder() {
  const pathname = usePathname()

  useEffect(() => {
    recordRoute(pathname)
  }, [pathname])

  useEffect(() => {
    const onClick = (e: MouseEvent) => recordClick(e.target)
    document.addEventListener('click', onClick, true)
    return () => document.removeEventListener('click', onClick, true)
  }, [])

  return null
}
