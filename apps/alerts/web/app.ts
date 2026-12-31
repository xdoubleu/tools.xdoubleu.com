import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const alerts: FramedApp = {
  id: 'alerts',
  name: 'Alerts',
  icon,
  pages: [
    { href: '/', label: 'Rules' },
    { href: '/hooks', label: 'Todos hooks' },
    { href: '/deliveries', label: 'Deliveries' },
    { href: '/settings', label: 'Settings' }
  ],
  push: true
}
