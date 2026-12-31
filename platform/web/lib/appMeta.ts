import pages from '../../../config/pages.json'
import iconVersions from './iconVersions.json'

export interface AppMeta {
  id: string
  name: string
  themeColor: string
  icon192: string
  icon512: string
  iconApple: string
  iconSvg: string
}

const names: Record<string, string> = {
  alerts: 'Alerts',
  books: 'Books',
  connections: 'Connections',
  factory: 'Factory',
  family: 'Family',
  feeds: 'Feeds',
  food: 'Food',
  games: 'Games',
  learningpaths: 'Learning paths',
  movies: 'Movies',
  polls: 'Polls',
  taste: 'Taste',
  todos: 'Todos',
  trains: 'Trains'
}

const themes: Record<string, string> = {
  alerts: '#e65100',
  food: '#e23d28'
}

const versions: Record<string, string> = iconVersions

/** The icon URL with its content version, so a changed icon gets a new address. */
function iconUrl(url: string, id: string): string {
  const version = versions[id]
  return version ? `${url}?v=${version}` : url
}

const tools: AppMeta = {
  id: 'tools',
  name: 'tools.xdoubleu.com',
  themeColor: '#7c3aed',
  icon192: iconUrl('/icon-192.png', 'tools'),
  icon512: iconUrl('/icon-512.png', 'tools'),
  iconApple: iconUrl('/apple-icon.png', 'tools'),
  iconSvg: iconUrl('/icon.svg', 'tools')
}

const known = new Set(pages.map(({ file }) => file.split('/')[1]))

/** The app this page server serves, from APP at build time or the host name. */
function appIdFor(request: Request): string {
  const chosen = process.env.APP
  if (chosen && known.has(chosen)) return chosen
  const host = new URL(request.url).hostname
  const first = host.split('.')[0]
  return known.has(first) ? first : ''
}

/** Name, theme colour and icons of the app for its manifest and home screen. */
export function appMetaFor(request: Request): AppMeta {
  const id = appIdFor(request)
  if (!id) return tools
  return {
    id,
    name: names[id] ?? id,
    themeColor: themes[id] ?? tools.themeColor,
    icon192: iconUrl(`/icons/${id}-192.png`, id),
    icon512: iconUrl(`/icons/${id}-512.png`, id),
    iconApple: iconUrl(`/icons/${id}-apple.png`, id),
    iconSvg: iconUrl(`/icons/${id}.svg`, id)
  }
}

/** The manifest a browser installs to the home screen. */
export function manifestFor(meta: AppMeta) {
  return {
    name: meta.name,
    short_name: meta.name,
    start_url: '/',
    scope: '/',
    display: 'standalone',
    background_color: '#ffffff',
    theme_color: meta.themeColor,
    icons: [
      { src: meta.icon192, sizes: '192x192', type: 'image/png' },
      { src: meta.iconApple, sizes: '180x180', type: 'image/png' },
      { src: meta.icon512, sizes: '512x512', type: 'image/png', purpose: 'any' },
      { src: meta.icon512, sizes: '512x512', type: 'image/png', purpose: 'maskable' },
      { src: meta.iconSvg, sizes: 'any', type: 'image/svg+xml' }
    ]
  }
}
