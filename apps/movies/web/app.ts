import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import { listHref } from '@/lib/listScope'
import './theme.css'

/** Movies, with a menu that stays on the visitor's own list or on their family's. */
export const moviesOn = (shared: boolean): FramedApp => ({
  id: 'movies',
  name: 'Movies',
  icon,
  pages: [
    { href: listHref('/', shared), label: 'Backlog' },
    { href: listHref('/stats', shared), label: 'Stats' },
    { href: listHref('/settings', shared), label: 'Settings' }
  ],
  action: { href: listHref('/add', shared), label: 'Add' }
})
