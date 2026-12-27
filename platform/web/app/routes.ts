import { route, type RouteConfig } from '@react-router/dev/routes'
// The one list of pages this server renders. The proxy (config/deploy.pages.yml)
// and the offline script (web/vite.config.ts) read it too. An app keeps its
// pages in its own web/routes.
import pages from '../../../config/pages.json'

const routes: RouteConfig = [
  route('healthz', 'healthz.ts'),
  ...pages.map((page) => route(page.prefix + page.params, `../../../${page.file}`))
]

export default routes
