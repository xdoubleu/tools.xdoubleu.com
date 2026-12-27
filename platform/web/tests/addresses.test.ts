import { globSync, readFileSync } from 'node:fs'
import path from 'node:path'
import pages from '../../../config/pages.json'
import { pagesOf } from './pages'

const site = 'http://localhost'
const repo = path.resolve(import.meta.dirname, '../../..')
const apps = [...new Set(pages.map(({ file }) => file.split('/')[1]))]

it('knows every app that runs on its own', () => {
  const own = globSync('cmd/*/main.go', { cwd: repo })
    .filter((file) => readFileSync(path.join(repo, file), 'utf8').includes('service.Run('))
    .map((file) => file.split(path.sep)[1])
  expect(apps.toSorted()).toEqual(own.toSorted())
})

describe.each(apps)('%s', (app) => {
  const own = pages.filter(({ file }) => file.startsWith(`apps/${app}/`))

  it('has its home page at the root of its address, and its name in no other', () => {
    expect(own.map((page) => page.path)).toContain('/')
    const named = own.filter((page) => page.path.startsWith(`/${app}`)).map((page) => page.path)
    // The one that takes a vote along to the new address.
    expect(named).toEqual(app === 'polls' ? ['/polls/vote/:token'] : [])
  })

  it.each([
    ['', '/'],
    ['?a=1&b=%2F', '/?a=1&b=%2F'],
    ['/', '/'],
    ['/new?a=1', '/new?a=1'],
    ['/a%2Fb/c', '/a%2Fb/c'],
    ['//evil.example', '/evil.example'],
    ['/\\evil.example', '/evil.example']
  ])(
    'leads its old address with “%s” to %s',
    async (rest, to) => {
      const handle = await pagesOf(app)
      for (const method of ['GET', 'POST']) {
        const res = await handle(new Request(`${site}/${app}${rest}`, { method }))
        expect(res.status).toBe(307)
        expect(res.headers.get('location')).toBe(to)
      }
    },
    60_000
  )
})
