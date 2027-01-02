import { FakeApi } from './fakeApi'
import { pagesOf } from './pages'

import { withoutScripts } from './pageHtml'
const api = new FakeApi()
let handle: (request: Request) => Promise<Response>

const site = 'http://localhost'
const zone = 'Europe/Brussels'

const book = {
  id: 'p1',
  domain: 'books',
  track: 'more',
  title: 'Hyperion',
  creator: 'Dan Simmons',
  year: 1989,
  url: 'https://books.example/hyperion',
  imageUrl: '',
  why: 'Like Dune.',
  sources: ['a', 'b', 'c', 'd'].map((host) => ({ url: `https://${host}.example/x`, title: '' })),
  score: 88,
  saved: false,
  accepted: false,
  onMyServices: false,
  canAccept: true,
  canMarkSeen: true
}
const series = {
  ...book,
  id: 'p2',
  domain: 'series',
  title: 'Dark',
  year: undefined,
  url: '',
  sources: [],
  feedback: 'hit',
  saved: true,
  accepted: true,
  onMyServices: true
}
const podcast = { ...book, id: 'p3', domain: 'podcasts', canAccept: false, canMarkSeen: false }
const run = { configured: true, generatedAt: '2029-12-24T23:30:00Z', pending: false, lastError: '' }
const sections = {
  summary: 'You love big ideas.',
  know: ['Space opera'],
  like: ['World-building'],
  drifting: [],
  bounce: ['Short games']
}
const profile = { ...run, sections, model: 'some/model' }
const domains = ['books', 'feeds', 'games', 'movies', 'series', 'podcasts'].map((domain) => ({
  domain,
  consumed: 0,
  liked: 0,
  disliked: 0
}))
const stats = {
  domains: [
    { ...domains[0], consumed: 3, liked: 2, disliked: 1, lastAt: '2029-12-24T23:30:00Z' },
    ...domains.slice(1)
  ],
  months: [
    { month: '2029-11', counts: { games: 4 } },
    { month: '2029-12', counts: { books: 3, games: 2 } }
  ],
  topTags: [{ name: 'sci-fi', liked: 2, domains: ['books'] }],
  topCreators: [],
  hitRates: [{ domain: 'books', track: 'more', hits: 2, misses: 1 }]
}
const event = {
  domain: 'books',
  itemId: 'b1',
  title: 'Dune',
  creator: 'Frank Herbert',
  tags: [],
  at: '2029-12-24T23:30:00Z',
  signal: 2,
  reason: 'rated 5★'
}
const show = {
  id: 's1',
  itunesId: 1,
  title: 'Hardcore History',
  author: 'Dan Carlin',
  artworkUrl: '',
  appleUrl: '',
  addedAt: '2029-12-24T23:30:00Z'
}
const drop = {
  domain: 'movies',
  app: 'movies',
  itemId: 'm1',
  title: 'Slow Film',
  verdict: 'consider_dropping',
  reason: 'You drop slow films.',
  confidence: 80,
  kept: false
}

const PICKS = 'GET /picks?list=mine&track=more'
const PROFILE = 'GET /profile?list=mine'
const STATS = 'GET /stats?list=mine'
const EVENTS = 'GET /events?list=mine&limit=50&offset=0'
const SHOWS = 'GET /shows'
const SEARCH = 'GET /search?query=history'
const BACKLOG = 'GET /backlog?list=mine'
const OURS = 'GET /backlog?list=family'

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
const changes = () =>
  api.calls.filter(({ what }) => !what.startsWith('GET')).map(({ what, body }) => [what, body])

beforeAll(async () => {
  vi.stubEnv('API_URL', await api.start())
  handle = await pagesOf('taste')
}, 60_000)

afterAll(() => api.stop())

beforeEach(() => {
  api.reset()
  api.answers = {
    [PICKS]: { ...run, picks: [book, series, podcast], email: false },
    [PROFILE]: profile,
    [STATS]: stats,
    [EVENTS]: { events: [event], more: false },
    [SHOWS]: [show, { ...show, id: 's2', title: 'Radiolab', author: '' }],
    [SEARCH]: [
      { itunesId: 1, title: 'Hardcore History', author: 'Dan', artworkUrl: '', favourite: true },
      { itunesId: 2, title: 'History of Rome', author: '', artworkUrl: '', favourite: false }
    ],
    [BACKLOG]: [
      drop,
      { ...drop, app: 'games', domain: 'games', itemId: '7', title: '', verdict: 'up_next' }
    ],
    [OURS]: [
      { ...drop, itemId: 'm2', title: 'Our Film' },
      { ...drop, itemId: 'm3', title: 'Kept Film', kept: true }
    ]
  }
  vi.spyOn(console, 'error').mockImplementation(() => undefined)
})

describe('the picks', () => {
  it('say what they are and why, and ask as the visitor', async () => {
    const html = await page('/')
    expect(html).toContain('Books · Dan Simmons · 1989')
    expect(html).toContain('Like Dune.')
    expect(html).toContain('href="https://books.example/hyperion"')
    expect(html).toContain('via c.example')
    expect(html).not.toContain('via d.example')
    expect(html).toContain('On your services')
    // Past midnight in Brussels already.
    expect(html).toMatch(/Picked 25\/12\/2029, 00:30/)
    expect(api.calls.find(({ what }) => what === PICKS)?.headers['x-user-id']).toBe('u1')
  })

  it('offer only what goes with each', async () => {
    const html = await page('/')
    expect(html.match(/>Add to backlog</g)).toHaveLength(1)
    expect(html.match(/>In your backlog</g)).toHaveLength(1)
    expect(html).toContain('Already read…')
    expect(html.match(/A while ago, not today/g)).toHaveLength(1)
    expect(html).toContain('aria-label="Unsave Dark"')
    // The answer that was given takes itself away.
    expect(html.match(/value="none"/g)).toHaveLength(1)
  })

  it('are narrowed by track and domain, which stay chosen', async () => {
    api.answers['GET /picks?list=family&domain=movies&saved=true'] = {
      ...run,
      picks: [{ ...book, track: 'broaden' }],
      email: false
    }
    const html = await page('/?list=shared&view=saved&domain=movies')
    expect(html).toContain('Books · Broaden your horizon')
    expect(html).toContain('read as one person')
    expect(html).toContain('href="/?list=shared&amp;domain=movies"')
    expect(html).toContain('href="/?list=shared&amp;view=saved&amp;domain=games"')
    expect(html).toContain('href="/profile?list=shared"')
    // The mails are about someone's own picks.
    expect(html).not.toContain('about new picks')
  })

  it('say when there are none, are being written, or went wrong', async () => {
    api.answers[PICKS] = { ...run, picks: [], email: true, pending: true, lastError: 'It failed.' }
    const html = await page('/')
    expect(html).toContain('No picks yet.')
    expect(html).toContain('Writing new picks…')
    expect(html).toContain('It failed.')
    expect(html).toContain('Stop the mails')
    expect(html).not.toContain('value="refresh"')
    api.answers[PICKS] = { ...run, configured: false, picks: [], email: true }
    expect(await page('/')).not.toContain('value="refresh"')
    api.answers['GET /picks?list=mine&saved=true'] = { ...run, picks: [], email: true }
    expect(await page('/?view=saved')).toContain('Nothing saved yet.')
  })

  it.each<[Record<string, string>, string, unknown]>([
    [{ feedback: 'miss' }, 'PUT feedback', { feedback: 'miss' }],
    [{ feedback: 'none' }, 'DELETE feedback', undefined],
    [{ intent: 'save' }, 'PUT saved', undefined],
    [{ intent: 'unsave' }, 'DELETE saved', undefined],
    [{ intent: 'accept' }, 'POST accept', undefined],
    [{ intent: 'seen', rating: '4' }, 'POST seen', { rating: 4, unknownDate: false }],
    [{ intent: 'seen', rating: '0', longAgo: 'on' }, 'POST seen', { rating: 0, unknownDate: true }]
  ])('change with %j', async (form, change, body) => {
    const res = await post('/?list=shared&view=saved', { ...form, id: 'p1', anchor: 'pick-p1' })
    expect(leadsTo(res)).toBe('/?list=shared&view=saved#pick-p1')
    const [method, what] = change.split(' ')
    expect(changes()).toEqual([[`${method} /picks/p1/${what}?list=family`, body]])
  })

  it('refuse anything else', async () => {
    const forms: Record<string, string>[] = [
      { intent: 'other' },
      { feedback: 'meh' },
      { intent: 'seen', rating: '6' }
    ]
    for (const form of forms) expect((await post('/', { ...form, id: 'p1' })).status).toBe(400)
    expect(changes()).toEqual([])
  })

  it('say when the app of a pick is away, and that a pick is gone', async () => {
    api.failures['POST /picks/p1/accept?list=mine'] = 500
    const res = await post('/', { intent: 'accept', id: 'p1' })
    expect(await res.text()).toContain('That didn’t save. Try again.')
    api.failures['POST /picks/p1/accept?list=mine'] = 404
    expect((await post('/', { intent: 'accept', id: 'p1' })).status).toBe(404)
  })

  it('turn the mails on and off', async () => {
    expect(await page('/')).toContain('Email me about new picks')
    const form = { intent: 'email', enabled: 'true', anchor: 'email' }
    expect(leadsTo(await post('/', form))).toBe('/#email')
    expect(changes()).toEqual([['PUT /picks/email', { enabled: true }]])
  })

  it.each([
    [409, 'no profile to write picks from'],
    [429, 'less than six hours ago'],
    [503, 'can’t be written here yet']
  ])('say why they can’t be refreshed after a %d', async (status, reason) => {
    const refresh = 'POST /picks/refresh?list=mine'
    api.failures[refresh] = status
    expect(await (await post('/', { intent: 'refresh' })).text()).toContain(reason)
    api.failures[refresh] = undefined
    expect(leadsTo(await post('/', { intent: 'refresh' }))).toBe('/')
  })

  it('need a session and access', async () => {
    api.failures[PICKS] = 401
    expect(leadsTo(await get('/'))).toBe('/auth/sign-in?next=%2F')
    api.failures[PICKS] = 403
    expect((await get('/')).status).toBe(403)
  })
})

describe('the profile', () => {
  it('is shown, without the parts that are empty', async () => {
    const html = await page('/profile')
    expect(html).toContain('You love big ideas.')
    expect(html).toContain('Space opera')
    expect(html).not.toContain('Drifting toward')
    expect(html).toContain('by some/model')
  })

  it('is refreshed, for the list that is open', async () => {
    api.answers['GET /profile?list=family'] = profile
    expect(await page('/profile?list=shared')).toContain('The family’s taste profile')
    expect(leadsTo(await post('/profile?list=shared', {}))).toBe('/profile?list=shared')
    expect(changes()).toEqual([['POST /profile/refresh?list=family', undefined]])
    api.failures['POST /profile/refresh?list=mine'] = 429
    expect(await (await post('/profile', {})).text()).toContain('less than six hours ago')
  })

  it('says when it can be refreshed again', async () => {
    api.answers[PROFILE] = { ...profile, nextRefreshAt: '2029-12-25T05:00:00Z' }
    const html = await page('/profile')
    expect(html).toContain('refreshed again after')
    expect(html).toContain('06:00')
    expect(html).not.toContain('value="refresh"')
  })

  it('says when there is none', async () => {
    const none = { ...profile, sections: undefined, generatedAt: undefined }
    api.answers[PROFILE] = { ...none, lastError: 'It failed.' }
    const html = await page('/profile')
    expect(html).toContain('No profile yet.')
    expect(html).toContain('It failed.')
    api.answers[PROFILE] = { ...none, pending: true }
    const pending = await page('/profile')
    expect(pending).toContain('Writing your profile…')
    expect(pending).not.toContain('No profile yet.')
    api.answers[PROFILE] = { ...none, configured: false }
    const away = await page('/profile')
    expect(away).toContain('this server has no key for')
    expect(away).not.toContain('value="refresh"')
  })
})

describe('the stats', () => {
  it('counts everything by colour per kind each month', async () => {
    const html = await page('/stats')
    expect(html).toMatch(/2 liked · 1 disliked · last 25\/12\/2029/)
    expect(html).toContain('0 + 4')
    expect(html).toContain('3 + 2')
    expect(html).toContain('Books')
    expect(html).toContain('Games')
    expect(html).toContain('Books 3, Games 2')
    expect(html).toContain('sci-fi')
    expect(html).toContain('No liked creators yet.')
    expect(html).toContain('67% (2 of 3)')
  })

  it('are empty at first', async () => {
    api.answers[STATS] = { ...stats, domains }
    expect(await page('/stats')).toContain('Nothing consumed yet.')
    api.answers[STATS] = { ...stats, hitRates: [] }
    expect(await page('/stats')).not.toContain('hit rate')
  })
})

describe('the history', () => {
  it('shows how each thing was liked', async () => {
    api.answers[EVENTS] = {
      events: [event, { ...event, itemId: 'b2', at: undefined, creator: '', reason: '' }],
      more: false
    }
    const html = await page('/history')
    expect(html).toMatch(/Books · Frank Herbert · 25\/12\/2029/)
    expect(html).toContain('rated 5★')
    expect(html).toContain('Loved')
    expect(html).toContain('>Books</p>')
    expect(html).not.toContain('Page 1')
  })

  it('has pages, and narrowing starts at the first', async () => {
    api.answers['GET /events?list=mine&domain=books&limit=50&offset=50'] = {
      events: [event],
      more: true
    }
    const html = await page('/history?domain=books&page=2')
    expect(html).toContain('href="/history?domain=books"')
    expect(html).toContain('href="/history?domain=books&amp;page=3"')
    expect(html).toContain('href="/history?domain=games"')
  })

  it('can be empty', async () => {
    api.answers[EVENTS] = { events: [], more: false }
    expect(await page('/history?page=0')).toContain('Nothing here yet.')
  })
})

describe('the favourite shows', () => {
  it('are listed, counted, searched and removed', async () => {
    expect(await page('/shows')).toContain('Radiolab')
    expect(await page('/shows')).toContain('2 shows count as podcasts')
    const html = await page('/shows?q=carlin')
    expect(html).toContain('Hardcore History')
    expect(html).toContain('1 of 2 shows count as podcasts')
    expect(html).not.toContain('Radiolab')
    expect(await page('/shows?q=zz')).toContain('No shows match.')
    expect(leadsTo(await post('/shows?q=carlin', { id: 's1' }))).toBe('/shows?q=carlin')
    expect(changes()).toEqual([['DELETE /shows/s1', undefined]])
  })

  it('can be none', async () => {
    api.answers[SHOWS] = []
    const html = await page('/shows')
    expect(html).toContain('No favourite shows yet.')
    expect(html).not.toContain('role="search"')
  })

  it('are added from iTunes', async () => {
    const html = await page('/shows/add?q=history')
    expect(html).toContain('aria-label="Add History of Rome"')
    expect(html).not.toContain('aria-label="Add Hardcore History"')
    const form = { itunesId: '2', anchor: 'show-2' }
    expect(leadsTo(await post('/shows/add?q=history', form))).toBe('/shows/add?q=history#show-2')
    expect(changes()).toEqual([['POST /shows', { itunesId: 2 }]])
  })

  it('need a longer search, that may find nothing', async () => {
    expect(await page('/shows/add')).not.toContain('at least two')
    expect(await page('/shows/add?q=h')).toContain('at least two characters')
    api.answers['GET /search?query=zz'] = []
    expect(await page('/shows/add?q=zz')).toContain('No podcasts match “zz”.')
  })

  it('say when iTunes is away', async () => {
    api.failures[SEARCH] = 503
    expect(await page('/shows/add?q=history')).toContain('iTunes is unavailable right now.')
    api.failures['POST /shows'] = 503
    const res = await post('/shows/add?q=history', { itunesId: '2' })
    expect(await res.text()).toContain('That didn’t save. Try again.')
  })
})

describe('the backlog', () => {
  it('says what is next and what to drop, on both lists', async () => {
    const html = await page('/backlog')
    expect(html).toContain('href="https://movies.xdoubleu.com/m1"')
    expect(html).toContain('href="https://movies.xdoubleu.com/m2?list=shared"')
    // One from before titles were kept.
    expect(html).toContain('aria-label="Open Game"')
    expect(html).not.toContain('aria-label="Keep Game"')
    expect(html).toContain('aria-label="Keep Slow Film"')
    expect(withoutScripts(html)).not.toContain('Kept Film')
  })

  it.each(['mine', 'family'])('keeps something on the list %s', async (list) => {
    const form = { app: 'movies', item: 'm1', list, anchor: 'movies' }
    expect(leadsTo(await post('/backlog', form))).toBe('/backlog#movies')
    expect(changes()).toEqual([[`PUT /backlog/movies/m1/kept?list=${list}`, undefined]])
  })
})
