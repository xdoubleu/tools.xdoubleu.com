import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const family: FramedApp = {
  id: 'family',
  name: 'Family',
  icon,
  pages: [{ href: '/', label: 'My family' }],
  action: { href: '/invite', label: 'Invite' }
}
