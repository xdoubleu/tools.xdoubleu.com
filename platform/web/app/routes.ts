import { route, type RouteConfig } from '@react-router/dev/routes'
// The one list of pages this server renders. The proxy (config/deploy.pages.yml)
// and the offline script (web/vite.config.ts) read it too. An app keeps its
// pages in its own web/routes.
import pages from '../../../config/pages.json'
// An app that still has its old pages at the same addresses on the old host keeps its
// own list, which only this server reads, until it moves for good.
import todosPages from '../../../apps/todos/web/routes.json'

const routes: RouteConfig = [
  route('healthz', 'healthz.ts'),
  ...pages.map((page) => route(page.prefix + page.params, `../../../${page.file}`)),
  ...todosPages.map(({ path, file }) => route(path, `../../../apps/todos/web/routes/${file}`))
]

export default routes
