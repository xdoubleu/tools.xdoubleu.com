import type { Config } from '@react-router/dev/config'

const config: Config = {
  // Forms posted from another site are refused. TLS ends at the proxy, so the
  // server sees http and has to be told its public names.
  allowedActionOrigins: [
    'tools.xdoubleu.com',
    'polls.xdoubleu.com',
    'trains.xdoubleu.com',
    'todos.xdoubleu.com',
    'family.xdoubleu.com',
    'connections.xdoubleu.com',
    'games.xdoubleu.com',
    'movies.xdoubleu.com',
    'feeds.xdoubleu.com',
    'food.xdoubleu.com',
    'books.xdoubleu.com',
    'taste.xdoubleu.com',
    'learningpaths.xdoubleu.com',
    'alerts.xdoubleu.com'
  ]
}

export default config
