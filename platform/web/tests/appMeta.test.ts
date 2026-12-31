import { vi } from 'vitest'
import { appMetaFor, manifestFor } from '../lib/appMeta'

const request = (host: string) => new Request(`https://${host}/`)

afterEach(() => {
  vi.unstubAllEnvs()
})

describe('app metadata for home screen and manifest', () => {
  it('uses the app the page server was built for when APP is known', () => {
    vi.stubEnv('APP', 'food')
    const meta = appMetaFor(request('localhost'))
    expect(meta.id).toBe('food')
    expect(meta.name).toBe('Food')
    expect(meta.icon192).toBe('/icons/mealplans-192.png')
    const manifest = manifestFor(meta)
    expect(manifest.name).toBe('Food')
    expect(manifest.theme_color).toBe('#e23d28')
    expect(manifest.icons.map((icon) => icon.src)).toContain('/icons/mealplans-192.png')
    expect(manifest.icons).toContainEqual({
      src: '/icons/mealplans-apple.png',
      sizes: '180x180',
      type: 'image/png'
    })
  })

  it('uses the host name for apps with and without their own icon set', () => {
    vi.stubEnv('APP', '')
    expect(appMetaFor(request('movies.xdoubleu.com')).iconApple).toBe('/icons/watchparty-apple.png')
    const polls = appMetaFor(request('polls.xdoubleu.com'))
    expect(polls.name).toBe('Polls')
    expect(polls.icon512).toBe('/icons/polls-512.png')
    expect(polls.themeColor).toBe('#7c3aed')
    expect(appMetaFor(request('learningpaths.xdoubleu.com')).name).toBe('Learning paths')
    const alerts = appMetaFor(request('alerts.xdoubleu.com'))
    expect(alerts.name).toBe('Alerts')
    expect(alerts.themeColor).toBe('#e65100')
  })

  it('falls back to the shared tools manifest when the host is not an app', () => {
    vi.stubEnv('APP', 'unknown')
    const meta = appMetaFor(request('localhost'))
    expect(meta.id).toBe('tools')
    expect(meta.icon192).toBe('/icon-192.png')
    const manifest = manifestFor(meta)
    expect(manifest.display).toBe('standalone')
    expect(manifest.start_url).toBe('/')
  })
})
