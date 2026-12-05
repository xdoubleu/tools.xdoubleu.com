import path from 'node:path'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'

// The embedded board bundle that wardkeep/ui serves (adr-0079). It builds the
// same components as the hosted app, so a board change needs no second copy.
export default defineConfig({
  root: path.resolve(import.meta.dirname, 'board'),
  plugins: [react(), tailwindcss()],
  resolve: { alias: { '@': path.resolve(import.meta.dirname) } },
  build: {
    outDir: path.resolve(import.meta.dirname, '../wardkeep/ui/dist'),
    emptyOutDir: true,
    chunkSizeWarningLimit: 1500
  }
})
