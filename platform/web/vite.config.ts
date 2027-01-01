import path from 'node:path'
import { reactRouter } from '@react-router/dev/vite'
import { serwist } from '@serwist/vite'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig, type Plugin } from 'vite'

const repo = path.resolve(import.meta.dirname, '../..')

// The shared components' packages go into the build, so the image needs only this
// package's own. jsdom reads files next to its code, so it can't be moved.
const bundlePackages: Plugin = {
  name: 'bundle-packages',
  apply: 'build',
  config: () => ({ ssr: { noExternal: true, external: ['jsdom'] } })
}

export default defineConfig({
  plugins: [
    tailwindcss(),
    reactRouter(),
    bundlePackages,
    serwist({
      swSrc: 'app/sw.ts',
      swDest: '../build/client/sw.js',
      globDirectory: 'build/client',
      globPatterns: ['*.{js,json,png,svg,html}'],
      injectionPoint: 'self.__SW_MANIFEST',
      rollupFormat: 'iife'
    })
  ],
  // The theme script and icons, shared with the browser-rendered app.
  publicDir: path.join(repo, 'web/public'),
  resolve: {
    alias: { '@platform': import.meta.dirname, '@': path.join(repo, 'web') }
  },
  // Not `assets`: the browser-rendered app has that path on the same host.
  build: { assetsDir: 'page-assets' },
  // What a page loads with `?worker&url` is a module, so it can load its parts when needed.
  worker: { format: 'es' },
  server: { fs: { allow: [repo] } }
})
