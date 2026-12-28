import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const learningPaths: FramedApp = {
  id: 'learningpaths',
  name: 'Learning paths',
  icon,
  pages: [
    { href: '/', label: 'Paths' },
    { href: '/settings', label: 'Settings' }
  ],
  // Short, or it takes two lines on a small phone.
  action: { href: '/new', label: 'New' }
}
