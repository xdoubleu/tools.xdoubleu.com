import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const books: FramedApp = {
  id: 'books',
  name: 'Books',
  icon,
  pages: [
    { href: '/', label: 'Reading' },
    { href: '/library', label: 'Library' },
    { href: '/stats', label: 'Stats' },
    { href: '/settings', label: 'Settings' }
  ],
  action: { href: '/add', label: 'Add' }
}
