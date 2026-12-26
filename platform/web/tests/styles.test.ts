import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import { build } from 'vite'

// A real build: in test mode Tailwind also sees the modules a test loads.
it('includes the styles that only an app uses', async () => {
  const result = await build({
    configFile: false,
    root: path.resolve(import.meta.dirname, '..'),
    logLevel: 'error',
    plugins: [tailwindcss()],
    build: {
      write: false,
      rollupOptions: { input: path.resolve(import.meta.dirname, '../app/app.css') }
    }
  })
  const css = JSON.stringify(result)
  expect(css).toContain('min-h-11')
  // Joined here, or Tailwind would find the class in this file.
  expect(css).toContain(['gap', '6'].join('-'))
})
