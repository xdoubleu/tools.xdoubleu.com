import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('taste', '/', 'picks.tsx'),
  appRoute('taste', '/profile', 'profile.tsx'),
  appRoute('taste', '/stats', 'stats.tsx'),
  appRoute('taste', '/shows', 'shows.tsx'),
  appRoute('taste', '/shows/add', 'add-show.tsx'),
  appRoute('taste', '/history', 'history.tsx'),
  appRoute('taste', '/backlog', 'backlog.tsx')
]
