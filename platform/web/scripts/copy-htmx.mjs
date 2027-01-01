// Copies htmx's minified script next to the page scripts in web/public, so pages load it
// without a bundler.
import { copyFileSync, mkdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'

const require = createRequire(import.meta.url)
const source = require.resolve('htmx.org/dist/htmx.min.js')
const outDir = path.resolve(import.meta.dirname, '../../../web/public')
mkdirSync(outDir, { recursive: true })
copyFileSync(source, path.join(outDir, 'htmx.min.js'))
