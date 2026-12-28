import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const games: FramedApp = {
  id: 'games',
  name: 'Games',
  icon,
  pages: [
    { href: '/', label: 'Library' },
    { href: '/stats', label: 'Stats' },
    { href: '/settings', label: 'Settings' }
  ]
}
