import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const trains: FramedApp = {
  id: 'trains',
  name: 'Trains',
  icon,
  pages: [{ href: '/', label: 'Plan' }],
  action: { href: '/', label: 'New trip' }
}
