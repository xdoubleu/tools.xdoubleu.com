import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('games', '/', 'library.tsx'),
  appRoute('games', '/library', 'old-library.ts'),
  appRoute('games', '/stats', 'stats.tsx'),
  appRoute('games', '/distribution/:bucket', 'distribution.tsx'),
  appRoute('games', '/settings', 'settings.tsx'),
  appRoute('games', '/refresh-state', 'refresh-state.ts'),
  appRoute('games', '/:id', 'game.tsx')
]
