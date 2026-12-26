import path from 'node:path'
import { reactRouter } from '@react-router/dev/vite'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'

const repo = path.resolve(import.meta.dirname, '../..')

export default defineConfig({
  plugins: [tailwindcss(), reactRouter()],
  // The theme script and icons, shared with the browser-rendered app.
  publicDir: path.join(repo, 'web/public'),
  resolve: {
    alias: { '@platform': import.meta.dirname, '@': path.join(repo, 'web') }
  },
  server: { fs: { allow: [repo] } }
})
