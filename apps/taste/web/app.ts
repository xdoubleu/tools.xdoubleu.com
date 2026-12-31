import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import { listHref } from '@/lib/listScope'
import './theme.css'

/**
 * Taste, with a menu that stays on the visitor's own list or on their family's. Shows are
 * only personal, and the backlog page has both lists.
 */
export const tasteOn = (shared: boolean): FramedApp => ({
  id: 'taste',
  name: 'Taste',
  icon,
  pages: [
    { href: listHref('/', shared), label: 'Picks' },
    { href: listHref('/profile', shared), label: 'Profile' },
    { href: listHref('/stats', shared), label: 'Stats' },
    { href: '/shows', label: 'Shows' },
    { href: listHref('/history', shared), label: 'History' },
    { href: '/backlog', label: 'Backlog' }
  ],
  push: true
})
