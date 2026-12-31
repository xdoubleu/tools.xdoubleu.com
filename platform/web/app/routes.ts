import { route, type RouteConfig } from '@react-router/dev/routes'
// The one list of pages this server renders. The offline script (web/vite.config.ts)
// reads it too. An app keeps its pages in its own web/routes.
import pages from '../../../config/pages.json'

const appOf = (file: string) => file.split('/')[1]

/**
 * An app's pages, and its old addresses under its name. Every app starts at the root, so
 * a build is for one: APP. The tests build all of them and take one each (tests/pages.ts).
 */
const appRoutes = (app: string) => [
  ...pages
    .filter(({ file }) => appOf(file) === app)
    .map(({ path, file }) => route(path, `../../../${file}`, { id: `${app}:${path}` })),
  route(`/${app}/*`, 'moved.ts', { id: `${app}:moved` })
]

const every = new Set(pages.map(({ file }) => appOf(file)))
const { APP } = process.env

const routes: RouteConfig = [
  route('env.js', 'env.ts'),
  route('healthz', 'healthz.ts'),
  route('app.webmanifest', 'manifest.ts'),
  route('sw.js', 'sw.ts'),
  route('push/*', 'push.ts'),
  ...(APP ? [APP] : [...every]).flatMap(appRoutes)
]

export default routes
