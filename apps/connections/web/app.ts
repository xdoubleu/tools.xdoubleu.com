import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const connections: FramedApp = {
  id: 'connections',
  name: 'Connections',
  icon,
  pages: [{ href: '/', label: 'My connections' }]
}
