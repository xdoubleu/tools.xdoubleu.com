import { route, type RouteConfig } from '@react-router/dev/routes'

const app = (name: string, file: string) => `../../../apps/${name}/web/routes/${file}`

// Every page this server renders. An app keeps its pages in its own web/routes.
const routes: RouteConfig = [
  route('healthz', 'healthz.ts'),
  route('polls/vote/:token', app('polls', 'shared-poll.tsx'))
]

export default routes
