import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const polls: FramedApp = {
  id: 'polls',
  name: 'Polls',
  icon,
  pages: [{ href: '/', label: 'My polls' }],
  action: { href: '/new', label: 'New poll' }
}
