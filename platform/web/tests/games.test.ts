import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

import { withoutScripts } from './pageHtml'
const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const zone = 'Europe/Brussels'
// Already the next day in Brussels, not yet in UTC.
const now = Temporal.Instant.from('2029-12-27T23:30:00Z')

const art = { imageUrl: '', smallCapsuleUrl: '', headerUrl: '' }
const portal = {
  ...art,
  id: 620,
  name: 'Portal 2',
  playtime: 90,
  completion: 50,
  favourite: false,
  coOp: true,
  delisted: false,
  lastSyncedAt: '2029-12-27T10:00:00Z'
}
const braid = { ...portal, id: 26800, name: 'Braid', completion: 0, favourite: true, coOp: false }
const library = {
  notStarted: [braid],
  inProgress: [portal],
  completed: [],
  currentRate: 40,
  realRate: 25,
  distribution: [{ label: '0–9%', games: 3 }]
}
const achievement = {
  name: 'Wake up',
  description: 'Survive',
  iconUrl: '',
  achieved: false,
  globalPercent: 80
}
const detail = {
  ...portal,
  achievements: [achievement, { ...achievement, name: 'The end', achieved: true }]
}
const series = {
  id: 's1',
  name: 'Portal',
  games: [{ id: 620, name: 'Portal 2', completion: 50, played: true, position: '2' }],
  played: 1,
  completed: 0,
  completion: 50
}

const LIBRARY = 'GET /library?mode=all'
const WISHLIST = 'GET /wishlist'
const SERIES = 'GET /series'
const REFRESH = 'GET /refresh'
const SETTINGS = 'GET /settings'
const GAME = 'GET /library/620'
const FAVOURITE = 'PUT /library/620/favourite'
const REFRESH_GAME = 'POST /library/620/refresh'
const YEAR = 'GET /progress?from=2028-12-28&to=2029-12-28'

const visitor = { Cookie: `time_zone=${encodeURIComponent(zone)}`, 'X-User-Id': 'u1' }
const get = (path: string) => handle(new Request(site + path, { headers: visitor }))
const page = async (path: string) => (await get(path)).text()
const post = (path: string, form: Record<string, string>) =>
  handle(
    new Request(site + path, {
      method: 'POST',
      body: new URLSearchParams(form),
      headers: visitor
    })
  )
const leadsTo = (res: Response) => res.headers.get('location')
const sent = (what: string) => api.calls.filter((c) => c.what === what).map((c) => c.body)

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('games')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [LIBRARY]: library,
    'GET /library?mode=co-op': { ...library, notStarted: [] },
    [WISHLIST]: [{ ...art, id: 7, name: 'Silksong' }],
    [SERIES]: [series],
    [REFRESH]: {
      running: false,
      failed: false,
      processed: 0,
      total: 0,
      lastSyncedAt: '2029-12-27T10:00:00Z'
    },
    [SETTINGS]: { connected: true },
    [GAME]: detail,
    'GET /recent': [{ ...portal, lastPlayedAt: '2029-12-26T23:30:00Z' }],
    [YEAR]: [
      { day: '2029-11-30', rate: 20 },
      { day: '2029-12-28', rate: 25 }
    ],
    'GET /distribution/5?mode=all': { label: '50–59%', games: [portal] }
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
  vi.spyOn(Temporal.Now, 'plainDateISO').mockImplementation((timeZone = 'UTC') =>
    now.toZonedDateTimeISO(timeZone).toPlainDate()
  )
})

describe('the library', () => {
  it('shows every shelf, and asks as the visitor', async () => {
    const html = await page('/')
    for (const text of ['Playing now (1)', 'Favourites (1)', 'Not started (1)', 'Wishlist (1)']) {
      expect(html).toContain(text)
    }
    expect(html).toContain('Total backlog: 2 games')
    expect(html).toContain('Last refresh: 27/12/2029, 11:00')
    expect(api.calls.find((c) => c.what === LIBRARY)?.headers['x-user-id']).toBe('u1')
  })

  it('shows one shelf, of one play mode', async () => {
    const html = await page('/?shelf=in-progress&mode=co-op')
    expect(html).toContain('In progress (1)')
    expect(html).toContain('Portal 2')
    expect(html).not.toContain('Silksong</a>')
    expect(html).toContain('href="/620?from=%2F%3Fshelf%3Din-progress%26mode%3Dco-op"')
  })

  it('finds games by name', async () => {
    const html = await page('/?q=BRA')
    expect(html).toContain('Braid')
    expect(withoutScripts(html)).not.toContain('Portal 2')
    expect(await page('/?q=zzz')).toContain('No games match your search.')
  })

  it('shows a part of a long shelf', async () => {
    const notStarted = Array.from({ length: 25 }, (_, id) => ({ ...braid, id, favourite: false }))
    api.answers[LIBRARY] = { ...library, notStarted }
    const html = await page('/')
    expect(html).toContain('Show all 25')
    expect(html).toContain('href="/?shelf=not-started"')
    expect(html).not.toContain('id="not-started-24"')
    expect(await page('/?shelf=not-started')).toContain('id="not-started-24"')
  })

  it('shows series', async () => {
    expect(await page('/?shelf=series')).toContain('1 of 1 played · 0 completed · 50% complete')
    const unplayed = { ...series.games[0], played: false, completion: 0 }
    api.answers[SERIES] = [{ ...series, games: [unplayed], played: 0 }]
    expect(await page('/?shelf=series')).toContain('Unplayed')
    api.answers[SERIES] = []
    expect(await page('/?shelf=series')).toContain('No series yet.')
  })

  it('shows without the wishlist and the series', async () => {
    api.failures = { [WISHLIST]: 502, [SERIES]: 500 }
    const html = await page('/')
    expect(html).toContain('Portal 2')
    expect(html).toContain('Steam wishlist')
    expect(await page('/?shelf=series')).toContain('game series')
  })

  it('was at another address', async () => {
    expect(leadsTo(await get('/library?shelf=done'))).toBe('/?shelf=done')
  })
})

describe('a refresh', () => {
  it('starts, and comes back to the page', async () => {
    const res = await post('/?mode=solo', { intent: 'refresh' })
    expect(sent('POST /refresh')).toHaveLength(1)
    expect(leadsTo(res)).toBe('/?mode=solo')
  })

  it('loads the page again until it is done', async () => {
    expect(await page('/')).not.toContain('http-equiv="refresh"')
    api.answers[REFRESH] = { running: true, failed: false, processed: 0, total: 0 }
    const html = await page('/')
    expect(html).toContain('http-equiv="refresh"')
    expect(html).toContain('Getting your games from Steam…')
    expect(html).not.toContain('Steam refresh progress')
  })

  it('shows how many games a running refresh has got through', async () => {
    api.answers[REFRESH] = {
      running: true,
      failed: false,
      processed: 2,
      total: 5,
      lastSyncedAt: '2029-12-27T10:00:00Z'
    }
    const html = await page('/')
    expect(html).toContain('Getting your games from Steam… 2 of 5 games')
    expect(html).toContain('role="progressbar"')
    expect(html).toContain('aria-label="Steam refresh progress"')
    expect(html).toContain('aria-valuenow="2"')
    expect(html).toContain('aria-valuemax="5"')
    expect(html).toContain('aria-valuetext="2 of 5 games"')
    expect(await page('/stats')).toContain('Getting your games from Steam… 2 of 5 games')
  })

  it('tells the page how far the refresh has got, for polling', async () => {
    const state = { running: true, failed: false, processed: 1, total: 2 }
    api.answers[REFRESH] = state
    const res = await get('/refresh-state')
    expect(res.status).toBe(200)
    expect(res.headers.get('content-type')).toContain('application/json')
    expect(res.headers.get('cache-control')).toBe('no-store')
    expect(await res.json()).toEqual(state)
  })

  it('says that it failed, or that Steam is missing', async () => {
    api.answers[REFRESH] = { running: false, failed: true }
    expect(await page('/')).toContain('The last refresh failed.')
    api.answers[SETTINGS] = { connected: false }
    expect(await page('/')).toContain('Connect Steam in Connections')
  })
})

describe('a favourite', () => {
  it('goes on and off, and comes back to the same place', async () => {
    const form = { intent: 'favourite', id: '620', anchor: 'in-progress-620' }
    expect(leadsTo(await post('/', form))).toBe('/#in-progress-620')
    await post('/distribution/5', { intent: 'unfavourite', id: '620' })
    expect(sent(FAVOURITE)).toEqual([{ favourite: true }, { favourite: false }])
    expect((await post('/', { intent: 'other' })).status).toBe(400)
  })
})

describe('the stats', () => {
  it('cover the year up to today, where the visitor is', async () => {
    const html = await page('/stats')
    expect(sent(YEAR)).toHaveLength(1)
    expect(html).toContain('Last played 27/12/2029')
    expect(html).toContain('href="/distribution/0"')
    expect(html).toContain('From 20% on 30/11/2029 to 25% on 28/12/2029')
    expect(html).toContain('30/11/2029: 20%')
  })

  it('cover another period', async () => {
    api.answers['GET /progress?from=2029-01-01&to=2029-02-01'] = []
    const html = await page('/stats?from=2029-01-01&to=2029-02-01')
    expect(html).toContain('No progress in this period.')
  })

  it('keep the play mode for another period, and can be empty', async () => {
    api.answers['GET /recent'] = []
    const html = await page('/stats?mode=co-op')
    expect(html).toMatch(/<input[^>]*name="mode"[^>]*value="co-op"/)
    expect(html).toContain('No recently played games.')
  })

  it('lead to the games in a range', async () => {
    expect(await page('/distribution/5')).toContain('Portal 2')
    api.answers['GET /distribution/5?mode=all'] = { label: '50–59%', games: [] }
    expect(await page('/distribution/5')).toContain('No games in this range.')
    expect((await get('/distribution/x')).status).toBe(404)
  })
})

describe('the settings', () => {
  it('show whether Steam is connected', async () => {
    expect(await page('/settings')).toContain('Your Steam account is connected.')
    api.answers[SETTINGS] = { connected: false }
    const html = await page('/settings')
    expect(html).toContain('No Steam account is connected.')
    expect(html).toContain('https://connections.xdoubleu.com')
  })
})

describe('a game', () => {
  it('shows what is left to do, and all of it when asked', async () => {
    const html = await page('/620')
    expect(html).toContain('Achievements (1/2)')
    expect(html).toContain('Wake up')
    expect(withoutScripts(html)).not.toContain('The end')
    expect(await page('/620?completed=1')).toContain('The end')
    api.answers[GAME] = { ...detail, delisted: true, achievements: [] }
    expect(await page('/620')).toContain('No achievements for this game.')
  })

  it('leads back to where it was opened', async () => {
    expect(await page('/620?from=%2Fstats%3Fmode%3Dsolo')).toContain('href="/stats?mode=solo"')
    expect(await page('/620?from=%2Fdistribution%2F5')).toContain('50–59%')
    expect(await page('/620?from=https%3A%2F%2Fevil.example')).not.toContain('href="https://evil')
  })

  it('follows someone who plays, only when asked', async () => {
    expect(withoutScripts(await page('/620'))).not.toContain(
      'Turn on JavaScript to refresh every minute'
    )
    expect(withoutScripts(await page('/620?follow=1'))).toContain(
      'Turn on JavaScript to refresh every minute'
    )
  })

  it('changes', async () => {
    expect(leadsTo(await post('/620?completed=1', { intent: 'no-co-op' }))).toBe('/620?completed=1')
    await post('/620', { intent: 'favourite' })
    await post('/620', { intent: 'refresh' })
    expect(sent('PUT /library/620/co-op')).toEqual([{ coOp: false }])
    expect(sent(FAVOURITE)).toEqual([{ favourite: true }])
    expect(sent(REFRESH_GAME)).toHaveLength(1)
    expect((await post('/620', { intent: 'other' })).status).toBe(400)
  })

  it('says that Steam did not answer', async () => {
    api.failures[REFRESH_GAME] = 502
    expect(await (await post('/620', { intent: 'refresh' })).text()).toContain(
      'Could not refresh the game.'
    )
  })

  it('does not exist', async () => {
    api.failures[GAME] = 404
    expect((await get('/620')).status).toBe(404)
    expect((await get('/braid')).status).toBe(404)
  })
})

it('sends someone without a session to sign in', async () => {
  api.failures[LIBRARY] = 401
  expect(leadsTo(await get('/'))).toBe('/auth/sign-in?next=%2F')
})
