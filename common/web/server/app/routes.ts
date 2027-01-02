import { route, type RouteConfig } from '@react-router/dev/routes'
import { appIds, appRoutes } from '../lib/appRoutes'

/**
 * An app's pages, and its old addresses under its name. Every app starts at the root, so
 * a build is for one: APP. The tests build all of them and take one each (tests/pages.ts).
 */
const appRoutesFor = (app: string) => [
  ...appRoutes[app],
  route(`/${app}/*`, 'moved.ts', { id: `${app}:moved` })
]

const { APP } = process.env
const selected = APP && appIds.includes(APP) ? [APP] : appIds

const routes: RouteConfig = [
  route('env.js', 'env.ts'),
  route('healthz', 'healthz.ts'),
  route('app.webmanifest', 'manifest.ts'),
  route('push/*', 'push.ts'),
  ...selected.flatMap(appRoutesFor)
]

export default routes
