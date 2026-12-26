import type { Config } from '@react-router/dev/config'

const config: Config = {
  // Forms posted from another site are refused. TLS ends at the proxy, so the
  // server sees http and has to be told its public name.
  allowedActionOrigins: ['tools.xdoubleu.com']
}

export default config
