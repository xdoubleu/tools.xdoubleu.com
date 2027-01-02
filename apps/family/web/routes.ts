import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('family', '/', 'family.tsx'),
  appRoute('family', '/invite', 'invite.tsx'),
  appRoute('family', '/received/:id', 'received.tsx'),
  appRoute('family', '/leave', 'leave.tsx')
]
