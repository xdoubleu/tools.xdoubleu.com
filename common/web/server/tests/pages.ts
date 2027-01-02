import { createRequestHandler } from 'react-router'

/** The page server of one app, as its own build has it. */
export async function pagesOf(app: string) {
  const build = await import('virtual:react-router/server-build')
  const own = <Route>(routes: Record<string, Route>) =>
    Object.fromEntries(
      Object.entries(routes).filter(([id]) => !id.includes(':') || id.startsWith(`${app}:`))
    )
  const assets = { ...build.assets, routes: own(build.assets.routes) }
  return createRequestHandler({ ...build, assets, routes: own(build.routes) }, 'production')
}
