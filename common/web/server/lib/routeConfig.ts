import { route, type RouteConfigEntry } from '@react-router/dev/routes'

/** A route file path is relative to the page server's app directory. */
export function appRoute(app: string, path: string, file: string): RouteConfigEntry {
  return route(path, `../../../../apps/${app}/web/routes/${file}`, { id: `${app}:${path}` })
}
