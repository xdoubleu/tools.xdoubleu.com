import { existsSync, readFileSync } from 'node:fs'
import path from 'node:path'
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
    expect(meta.icon192).toMatch(/^\/icons\/food-192\.png\?v=[0-9a-f]+$/)
    const manifest = manifestFor(meta)
    expect(manifest.name).toBe('Food')
    expect(manifest.theme_color).toBe('#e23d28')
    expect(manifest.icons.map((icon) => icon.src)).toContain(meta.icon192)
    expect(manifest.icons).toContainEqual({
      src: expect.stringMatching(/^\/icons\/food-apple\.png\?v=[0-9a-f]+$/),
      sizes: '180x180',
      type: 'image/png'
    })
  })

  it('uses the host name for apps with and without their own icon set', () => {
    vi.stubEnv('APP', '')
    expect(appMetaFor(request('movies.xdoubleu.com')).iconApple).toMatch(
      /^\/icons\/movies-apple\.png\?v=[0-9a-f]+$/
    )
    const polls = appMetaFor(request('polls.xdoubleu.com'))
    expect(polls.name).toBe('Polls')
    expect(polls.icon512).toMatch(/^\/icons\/polls-512\.png\?v=[0-9a-f]+$/)
    expect(polls.themeColor).toBe('#7c3aed')
    expect(appMetaFor(request('learningpaths.xdoubleu.com')).name).toBe('Learning paths')
    const alerts = appMetaFor(request('alerts.xdoubleu.com'))
    expect(alerts.name).toBe('Alerts')
    expect(alerts.themeColor).toBe('#e65100')
  })

  it('falls back to the shared manifest when the host is not an app', () => {
    vi.stubEnv('APP', 'unknown')
    const meta = appMetaFor(request('localhost'))
    expect(meta.id).toBe('apps')
    expect(meta.icon192).toMatch(/^\/icon-192\.png\?v=[0-9a-f]+$/)
    const manifest = manifestFor(meta)
    expect(manifest.display).toBe('standalone')
    expect(manifest.start_url).toBe('/')
  })

  it('serves every page app its own svg, not the old static copy', () => {
    const repo = path.resolve(import.meta.dirname, '../../../..')
    for (const id of ['alerts', 'books', 'feeds', 'food', 'movies', 'todos']) {
      const own = path.join(repo, 'apps', id, 'web', 'icon.svg')
      const published = path.join(repo, 'common', 'web', 'ui', 'public', 'icons', `${id}.svg`)
      expect(existsSync(published)).toBe(true)
      expect(readFileSync(published, 'utf8')).toBe(readFileSync(own, 'utf8'))
    }
  })

  it('versions each app icon by its content so a changed icon gets a new URL', () => {
    vi.stubEnv('APP', '')
    const first = appMetaFor(request('feeds.xdoubleu.com'))
    const versions = JSON.parse(
      readFileSync(path.resolve(import.meta.dirname, '../lib/iconVersions.json'), 'utf8')
    )
    expect(first.iconApple).toBe(`/icons/feeds-apple.png?v=${versions.feeds}`)
    expect(first.icon192).toBe(`/icons/feeds-192.png?v=${versions.feeds}`)
    expect(first.icon512).toBe(`/icons/feeds-512.png?v=${versions.feeds}`)
    expect(first.iconSvg).toBe(`/icons/feeds.svg?v=${versions.feeds}`)
  })
})
