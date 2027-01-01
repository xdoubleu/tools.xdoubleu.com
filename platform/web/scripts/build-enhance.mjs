// Builds the shared enhancement layer (htmx and the page's rules around it) into a static
// script next to the page scripts in web/public, so pages load it without a bundler.
import path from 'node:path'
import { build } from 'vite'

const here = import.meta.dirname
await build({
  configFile: false,
  logLevel: 'warn',
  build: {
    lib: {
      entry: path.resolve(here, '../enhance.ts'),
      formats: ['iife'],
      name: 'Enhance',
      fileName: () => 'enhance.js'
    },
    outDir: path.resolve(here, '../../../web/public'),
    emptyOutDir: false,
    minify: true,
    sourcemap: false,
    target: 'es2022'
  }
})
