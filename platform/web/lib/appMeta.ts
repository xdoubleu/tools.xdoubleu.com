import pages from '../../../config/pages.json'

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

// Apps whose icons are already in web/public/icons under another name.
const iconSets: Record<string, string> = {
  food: 'mealplans',
  movies: 'watchparty'
}

const themes: Record<string, string> = {
  alerts: '#e65100',
  food: '#e23d28'
}

const tools: AppMeta = {
  id: 'tools',
  name: 'tools.xdoubleu.com',
  themeColor: '#7c3aed',
  icon192: '/icon-192.png',
  icon512: '/icon-512.png',
  iconApple: '/apple-icon.png',
  iconSvg: '/icon.svg'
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
  const icon = iconSets[id] ?? id
  return {
    id,
    name: names[id] ?? id,
    themeColor: themes[id] ?? tools.themeColor,
    icon192: `/icons/${icon}-192.png`,
    icon512: `/icons/${icon}-512.png`,
    iconApple: `/icons/${icon}-apple.png`,
    iconSvg: `/icons/${icon}.svg`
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
