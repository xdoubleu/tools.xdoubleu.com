import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const polls: FramedApp = {
  id: 'polls',
  name: 'Polls',
  pages: [{ href: '/polls', label: 'My polls' }],
  action: { href: '/polls/new', label: 'New poll' }
}
