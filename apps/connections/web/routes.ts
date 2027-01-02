import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('connections', '/', 'connections.tsx'),
  appRoute('connections', '/callback/:site', 'callback.ts')
]
