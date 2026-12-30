import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const feeds: FramedApp = {
  id: 'feeds',
  name: 'Feeds',
  icon,
  pages: [
    { href: '/', label: 'Stream' },
    { href: '/saved', label: 'Saved' },
    { href: '/manage', label: 'Manage' },
    { href: '/settings', label: 'Settings' }
  ],
  action: { href: '/add', label: 'Add' },
  push: true
}
