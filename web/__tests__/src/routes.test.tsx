import { render, waitFor } from '@testing-library/react'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { pageRoutes, redirectRoutes, routePath, router, serverPageRoutes } from '@/src/routes'

describe('routePath', () => {
  it.each([
    ['../app/page.tsx', ''],
    ['../app/feeds/page.tsx', 'feeds'],
    ['../app/books/[id]/read/page.tsx', 'books/:id/read'],
    ['../app/books/stats/page.tsx', 'books/stats'],
    ['../../apps/feeds/web/pages/page.tsx', 'feeds'],
    ['../../apps/games/web/pages/distribution/[bucket]/page.tsx', 'games/distribution/:bucket'],
    [
      '../app/books/external/[provider]/[providerId]/page.tsx',
      'books/external/:provider/:providerId'
    ]
  ])('maps %s to %j', (file, path) => {
    expect(routePath(file)).toBe(path)
  })
})

describe('pageRoutes', () => {
  it('loads each page lazily as the route component', async () => {
    const Page = () => null
    const routes = pageRoutes({
      '../app/trains/[journeyId]/page.tsx': async () => ({ default: Page })
    })

    expect(routes).toHaveLength(1)
    expect(routes[0].path).toBe('trains/:journeyId')
    const { lazy } = routes[0]
    if (typeof lazy !== 'function') throw new Error('expected a lazy route')
    expect(await lazy()).toEqual({ Component: Page })
  })
})

describe('redirectRoutes', () => {
  it.each([
    ['/books/feed', '/feeds'],
    ['/feeds/curated', '/feeds'],
    ['/feeds/settings', '/feeds'],
    ['/feeds/stats', '/feeds'],
    ['/feeds/health', '/feeds'],
    ['/monitoring/connections', '/connections'],
    ['/feeds/expired', '/feeds'],
    ['/feeds/filtered', '/feeds'],
    ['/learningpaths', '/learningpaths/list']
  ])('sends %s on to %s', async (from, to) => {
    const router = createMemoryRouter([...redirectRoutes, { path: '*', Component: () => null }], {
      initialEntries: [from]
    })
    render(<RouterProvider router={router} />)
    await waitFor(() => expect(router.state.location.pathname).toBe(to))
  })

  it.each([
    ['/feeds/settings', '?sheet=settings'],
    ['/feeds/health', '?sheet=settings'],
    ['/feeds/stats', '?sheet=manage'],
    ['/feeds/expired', '?sheet=hidden'],
    ['/feeds/filtered?feed=f-1', '?sheet=hidden&feed=f-1']
  ])('opens the sheet for %s', async (from, search) => {
    const router = createMemoryRouter([...redirectRoutes, { path: '*', Component: () => null }], {
      initialEntries: [from]
    })
    render(<RouterProvider router={router} />)
    await waitFor(() => expect(router.state.location.search).toBe(search))
  })
})

describe('serverPageRoutes', () => {
  it('has the browser load a page of the page server', async () => {
    const polls = serverPageRoutes.find((route) => route.path === '/polls/*')
    if (typeof polls?.loader !== 'function') throw new Error('expected a loader')
    const url = 'http://localhost/polls/new'
    const res: unknown = await polls.loader(
      // @ts-expect-error -- the loader reads only the request
      { request: new Request(url) }
    )
    if (!(res instanceof Response)) throw new Error('expected a response')
    expect(res.headers.get('Location')).toBe(url)
    expect(res.headers.get('X-Remix-Reload-Document')).toBe('true')
  })

  it('has the browser load every app that moved', () => {
    expect(serverPageRoutes.map((route) => route.path)).toEqual([
      '/polls/*',
      '/trains/*',
      '/todos/*',
      '/games/*',
      '/movies/*',
      '/food/*',
      '/mealplans/*',
      '/recipes/*',
      '/shoppinglist/*'
    ])
  })
})

describe('router', () => {
  it("finds each app's pages and can load them", async () => {
    const routes = router.routes[0].children ?? []
    const taste = routes.filter((route) => route.path?.startsWith('taste'))
    expect(taste.map((route) => route.path)).toContain('taste/backlog')
    for (const route of taste) {
      expect(typeof route.lazy).toBe('function')
      if (typeof route.lazy === 'function') {
        expect((await route.lazy()).Component).toBeDefined()
      }
    }
  })
})
