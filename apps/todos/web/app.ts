import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const todos: FramedApp = {
  id: 'todos',
  name: 'Todos',
  icon,
  pages: [
    { href: '/', label: 'Inbox' },
    { href: '/today', label: 'Today' },
    { href: '/upcoming', label: 'Upcoming' },
    { href: '/lists', label: 'Lists' }
  ],
  // Short, or it takes two lines on a small phone.
  action: { href: '/new', label: 'Add' }
}
