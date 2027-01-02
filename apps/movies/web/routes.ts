import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('movies', '/', 'backlog.tsx'),
  appRoute('movies', '/add', 'add.tsx'),
  appRoute('movies', '/stats', 'stats.tsx'),
  appRoute('movies', '/settings', 'settings.tsx'),
  appRoute('movies', '/:id', 'title.tsx')
]
