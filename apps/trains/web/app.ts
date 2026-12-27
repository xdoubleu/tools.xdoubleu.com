import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const trains: FramedApp = {
  id: 'trains',
  name: 'Trains',
  icon,
  pages: [{ href: '/trains', label: 'Plan' }],
  action: { href: '/trains', label: 'New trip' }
}
