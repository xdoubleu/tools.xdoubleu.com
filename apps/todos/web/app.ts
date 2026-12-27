import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const todos: FramedApp = {
  id: 'todos',
  name: 'Todos',
  icon,
  pages: [
    { href: '/todos', label: 'Inbox' },
    { href: '/todos/today', label: 'Today' },
    { href: '/todos/upcoming', label: 'Upcoming' },
    { href: '/todos/lists', label: 'Lists' }
  ],
  // Short, or it takes two lines on a small phone.
  action: { href: '/todos/new', label: 'Add' }
}
